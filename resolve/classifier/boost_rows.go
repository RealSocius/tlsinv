package classifier

import (
	"encoding/csv"
	"os"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// writeRows writes one feature per column and, withLabel, the label last.
func writeRows(path string, observations []model.Observation, features []int, withLabel bool) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	writer := csv.NewWriter(file)
	for _, connection := range observations {
		if err := writer.Write(csvRow(connection, features, withLabel)); err != nil {
			file.Close()
			return err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		file.Close()
		return err
	}

	return file.Close()
}

func csvRow(connection model.Observation, features []int, withLabel bool) []string {
	row := make([]string, 0, len(features)+1)
	for _, feature := range features {
		row = append(row, connection.Features[feature])
	}

	if withLabel {
		row = append(row, connection.Label)
	}

	return row
}
