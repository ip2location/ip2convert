package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"io"
	"math/big"
	"net"
	"os"
	"strconv"
	"strings"
)

func ConvertCSV2MMDB(input string, output string, mmdbType string) {
	var err error
	var inFile *os.File
	inFile, err = os.Open(input)
	if err != nil {
		fmt.Printf("Invalid input file %v.\n", input)
		return
	}
	defer inFile.Close()

	var outFile *os.File
	outFile, err = os.Create(output)
	if err != nil {
		fmt.Printf("Could not create output file %v.\n", output)
		return
	}
	defer outFile.Close()

	delim := ','
	ipVersion := 6 // default should be 6 which should cover both IPv4 and IPv6

	var rdr *csv.Reader

	var dbDesc string
	var dbType string

	if mmdbType == "country" {
		dbType = "GeoLite2-Country"         // need this to be able to use the Maxmind API for GeoLite2 Country
		dbDesc = "GeoLite2Country database" // need this to be able to use the Maxmind API for GeoLite2 Country
	} else if mmdbType == "city" {
		dbType = "GeoLite2-City"         // need this to be able to use the Maxmind API for GeoLite2 City
		dbDesc = "GeoLite2City database" // need this to be able to use the Maxmind API for GeoLite2 City
	} else {
		fmt.Println("Invalid MMDB type.")
		return
	}
	var tree *mmdbwriter.Tree

	inFileBuffered := bufio.NewReaderSize(inFile, 65536)

	entryCnt := 0
	csvRdr := csv.NewReader(inFileBuffered)
	csvRdr.Comma = delim
	csvRdr.LazyQuotes = true

	rdr = csvRdr

	for {
		parts, err := rdr.Read()
		if err == io.EOF {
			break
		} else if err != nil {
			fmt.Println("Unable to read input file.")
			return
		} else if mmdbType == "country" && len(parts) != 4 {
			fmt.Println("DB1 CSV should have 4 columns.")
			return
		} else if mmdbType == "city" && len(parts) != 10 {
			fmt.Println("DB11 CSV should have 10 columns.")
			return
		}

		if tree == nil {
			tree, err = mmdbwriter.New(
				mmdbwriter.Options{
					DatabaseType: dbType,
					Description: map[string]string{
						"en": dbDesc,
					},
					DisableIPv4Aliasing:     false,
					IncludeReservedNetworks: true,
					Languages:               []string{"en"},
					IPVersion:               ipVersion,
				},
			)
			if err != nil {
				fmt.Println("Could not create tree.")
				return
			}
		}

		if mmdbType == "country" {
			err = AppendDB1CSVRecord(delim, parts, tree)
			if err != nil {
				fmt.Println("Invalid CSV data.")
				return
			}
		} else if mmdbType == "city" {
			err = AppendDB11CSVRecord(delim, parts, tree)
			if err != nil {
				fmt.Println("Invalid CSV data.")
				return
			}
		}

		entryCnt += 1
	}

	if entryCnt == 0 {
		fmt.Println("Nothing to import.")
		return
	}

	fmt.Fprintf(os.Stderr, "Writing to %s (%v entries)\n", output, entryCnt)
	if _, err := tree.WriteTo(outFile); err != nil {
		fmt.Println("Writing out to tree failed.")
	}
}

func AppendDB1CSVRecord(delim rune, parts []string, tree *mmdbwriter.Tree) error {
	var err error

	// these 2 fields are used for the special case where we need to split a range due the Go handling of IPv4-mapped IPv6 being treated as plain IPv4
	oriStartNum := parts[0]
	oriEndNum := parts[1]

	skipSpecialCase := false

	if oriEndNum == "281474976710655" {
		// should be LITE CSV which does not have range with IPv4 start and IPv6 end
		skipSpecialCase = true
	}

	startNum := new(big.Int)
	startNum, _ = startNum.SetString(parts[0], 10)

	endNum := new(big.Int)
	endNum, _ = endNum.SetString(parts[1], 10)

	var startIp net.IP
	var endIp net.IP

	if startIp, err = DecimalToIPv4(startNum); err != nil {
		if startIp, err = DecimalToIPv6(startNum); err != nil {
			return err
		}
	}
	parts[0] = startIp.String()

	if endIp, err = DecimalToIPv4(endNum); err != nil {
		if endIp, err = DecimalToIPv6(endNum); err != nil {
			return err
		}
	}
	parts[1] = endIp.String()

	record := mmdbtype.Map{}

	country := mmdbtype.Map{
		"iso_code": mmdbtype.String(parts[2]),
		"names": mmdbtype.Map{
			"en": mmdbtype.String(parts[3]),
		},
	}
	record["country"] = country

	if err = tree.InsertRange(startIp, endIp, record); err != nil {
		if skipSpecialCase {
			if strings.Contains(err.Error(), "start & end IPs did not give valid range") { // special case where start IP is IPv4-mapped IPv6 (converted by Go into plain IPv4)
				// need to split into 2 ranges
				splitIPv4 := make([]string, len(parts))
				splitIPv6 := make([]string, len(parts))
				copy(splitIPv4, parts)
				copy(splitIPv6, parts)

				splitIPv4[0] = oriStartNum
				splitIPv4[1] = "281474976710655"
				splitIPv6[0] = "281474976710656"
				splitIPv6[1] = oriEndNum

				if err = AppendDB1CSVRecord(delim, splitIPv4, tree); err != nil {
					return err
				}
				if err = AppendDB1CSVRecord(delim, splitIPv6, tree); err != nil {
					return err
				}
			} else if !strings.Contains(err.Error(), "which is in an aliased network") {
				return err
			}
		}
	}
	return nil
}

func AppendDB11CSVRecord(delim rune, parts []string, tree *mmdbwriter.Tree) error {
	var err error

	// these 2 fields are used for the special case where we need to split a range due the Go handling of IPv4-mapped IPv6 being treated as plain IPv4
	oriStartNum := parts[0]
	oriEndNum := parts[1]

	skipSpecialCase := false

	if oriEndNum == "281474976710655" {
		// should be LITE CSV which does not have range with IPv4 start and IPv6 end
		skipSpecialCase = true
	}

	startNum := new(big.Int)
	startNum, _ = startNum.SetString(parts[0], 10)

	endNum := new(big.Int)
	endNum, _ = endNum.SetString(parts[1], 10)

	var startIp net.IP
	var endIp net.IP

	if startIp, err = DecimalToIPv4(startNum); err != nil {
		if startIp, err = DecimalToIPv6(startNum); err != nil {
			return err
		}
	}
	parts[0] = startIp.String()

	if endIp, err = DecimalToIPv4(endNum); err != nil {
		if endIp, err = DecimalToIPv6(endNum); err != nil {
			return err
		}
	}
	parts[1] = endIp.String()

	record := mmdbtype.Map{}

	country := mmdbtype.Map{
		"iso_code": mmdbtype.String(parts[2]),
		"names": mmdbtype.Map{
			"en": mmdbtype.String(parts[3]),
		},
	}
	subdivision := mmdbtype.Map{
		"names": mmdbtype.Map{
			"en": mmdbtype.String(parts[4]),
		},
	}
	subdivisions := mmdbtype.Slice{subdivision}

	city := mmdbtype.Map{
		"names": mmdbtype.Map{
			"en": mmdbtype.String(parts[5]),
		},
	}
	var lat float64
	var long float64
	if lat, err = strconv.ParseFloat(parts[6], 64); err != nil {
		return err
	}
	if long, err = strconv.ParseFloat(parts[7], 64); err != nil {
		return err
	}

	location := mmdbtype.Map{
		"latitude":  mmdbtype.Float64(lat),
		"longitude": mmdbtype.Float64(long),
	}

	// assume case and spelling all up-to-date with cities list
	if olson, ok := olsonTimeZone[parts[2]+"|"+parts[4]+"|"+parts[5]]; ok {
		location["time_zone"] = mmdbtype.String(olson)
	}

	postal := mmdbtype.Map{
		"code": mmdbtype.String(parts[8]),
	}

	record["country"] = country
	record["city"] = city
	record["postal"] = postal
	record["location"] = location
	record["subdivisions"] = subdivisions

	if err = tree.InsertRange(startIp, endIp, record); err != nil {
		if skipSpecialCase {
			if strings.Contains(err.Error(), "start & end IPs did not give valid range") { // special case where start IP is IPv4-mapped IPv6 (converted by Go into plain IPv4)
				// need to split into 2 ranges
				splitIPv4 := make([]string, len(parts))
				splitIPv6 := make([]string, len(parts))
				copy(splitIPv4, parts)
				copy(splitIPv6, parts)

				splitIPv4[0] = oriStartNum
				splitIPv4[1] = "281474976710655"
				splitIPv6[0] = "281474976710656"
				splitIPv6[1] = oriEndNum

				if err = AppendDB11CSVRecord(delim, splitIPv4, tree); err != nil {
					return err
				}
				if err = AppendDB11CSVRecord(delim, splitIPv6, tree); err != nil {
					return err
				}
			} else if !strings.Contains(err.Error(), "which is in an aliased network") {
				return err
			}
		}
	}
	return nil
}
