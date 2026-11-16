// Package duck runs DuckDB queries inside a directory.
package duck

import (
	"encoding/json"
	"strings"

	"github.com/RealSocius/tlsinv/internal/sh"
)

// JSON decodes the rows of sql into into; an empty output leaves it untouched.
func JSON(dir, sql string, into any) error {
	out, err := sh.Out(dir, nil, "duckdb", "-json", "-c", sql)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == "" {
		return nil
	}
	return json.Unmarshal([]byte(out), into)
}

// Scalar returns the one value sql selects, trimmed, also on error.
func Scalar(dir, sql string) (string, error) {
	return sh.Line(dir, "duckdb", "-noheader", "-list", "-c", sql)
}

// Exec runs sql for its side effects.
func Exec(dir, sql string) error {
	_, err := sh.Out(dir, nil, "duckdb", "-c", sql)
	return err
}
