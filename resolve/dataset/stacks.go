package dataset

import (
	"encoding/csv"
	"fmt"
	"os"
)

// readStacks reads program,stack[,release] lines; a line with a release
// applies only to hosts of that release and takes precedence.
func readStacks(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, err
	}

	stacks := map[string]string{}
	for i, record := range records {
		if i == 0 && record[0] == "program" {
			continue
		}

		switch len(record) {
		case 2:
			stacks[record[0]] = record[1]
		case 3:
			stackKey := record[0]
			if record[2] != "" {
				stackKey += "@" + record[2]
			}

			stacks[stackKey] = record[1]
		default:
			return nil, fmt.Errorf("%s line %d: want program,stack[,release]", path, i+1)
		}
	}

	return stacks, nil
}
