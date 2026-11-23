package results

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
)

// WriteParquet writes rows as JSON lines and has DuckDB turn them into a
// Parquet file next to them.
func WriteParquet(directory, name string, rows []map[string]any) error {
	linesPath := filepath.Join(directory, name+".jsonl")
	file, err := os.Create(linesPath)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(file)
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			file.Close()
			return err
		}
	}

	if err := file.Close(); err != nil {
		return err
	}
	defer os.Remove(linesPath)

	return duckdb.Exec(directory, "COPY (SELECT * FROM read_json_auto('"+name+".jsonl')) TO '"+name+".parquet' (FORMAT parquet)")
}
