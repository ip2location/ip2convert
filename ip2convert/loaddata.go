package main

import (
	"bufio"
	"embed"
	"encoding/csv"
	"errors"
	"io"
)

//go:embed data/IP2LOCATION-OLSON-TIMEZONE.CSV
var olsonTimeZoneData embed.FS

func LoadOlsonTimeZone() error {
	inFile, err := olsonTimeZoneData.Open("data/IP2LOCATION-OLSON-TIMEZONE.CSV")
	if err != nil {
		return errors.New("invalid Olson timezone file")
	}
	defer inFile.Close()

	inFileBuffered := bufio.NewReaderSize(inFile, 65536)

	rdr := csv.NewReader(inFileBuffered)
	rdr.Comma = ','
	rdr.FieldsPerRecord = 4

	// Skip the CSV header row.
	if _, err := rdr.Read(); err != nil {
		return errors.New("unable to read Olson timezone file header")
	}

	for {
		parts, err := rdr.Read()

		if err == io.EOF {
			break
		} else if errors.Is(err, csv.ErrFieldCount) {
			return errors.New("Olson timezone file should have 4 columns")
		} else if err != nil {
			return errors.New("unable to read Olson timezone file")
		}

		// Map key is country code + state + city combo.
		olsonTimeZone[parts[0]+"|"+parts[1]+"|"+parts[2]] = parts[3]
	}

	return nil
}
