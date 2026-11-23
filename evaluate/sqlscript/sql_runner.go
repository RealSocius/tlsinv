// Package sqlscript runs the evaluation queries with DuckDB in the run directory.
package sqlscript

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

// Run runs one embedded .sql script and copies what it prints to report, also when it fails.
func Run(recording run.Run, script []byte, report io.Writer) error {
	queryOutput, err := shell.Out(recording.Directory, bytes.NewReader(script), "duckdb")
	fmt.Fprint(report, queryOutput)

	return err
}

// Count runs a query that returns one count.
func Count(recording run.Run, query string) (int, error) {
	count, err := duckdb.Scalar(recording.Directory, query)
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(count)
}

// WriteJSONLines writes one JSON value per line to path, for a script to read.
func WriteJSONLines(path string, jsonLines []string) error {
	return os.WriteFile(path, []byte(strings.Join(jsonLines, "\n")+"\n"), 0o644)
}
