// Package duckdb runs DuckDB queries inside a directory.
package duckdb

import (
	"encoding/json"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// Variable is a DuckDB variable a query reads with getvariable.
type Variable struct {
	Name  string
	Value string
}

// JSON decodes the rows of query into into; an empty stdout leaves it untouched.
func JSON(directory, query string, into any) error {
	stdout, err := shell.Out(directory, nil, "duckdb", "-json", "-c", query)
	if err != nil {
		return err
	}

	if strings.TrimSpace(stdout) == "" {
		return nil
	}

	return json.Unmarshal([]byte(stdout), into)
}

// Scalar returns the one value query selects, trimmed, also on error.
func Scalar(directory, query string) (string, error) {
	return shell.Line(directory, "duckdb", "-noheader", "-list", "-c", query)
}

// Statement sets the variable, its value quoted as an SQL string.
func (variable Variable) Statement() string {
	return "SET VARIABLE " + variable.Name + " = '" + strings.ReplaceAll(variable.Value, "'", "''") + "';"
}

// Script sets every variable, then runs the queries, one statement per line.
func Script(variables []Variable, queries ...string) string {
	statements := make([]string, 0, len(variables)+len(queries))
	for _, variable := range variables {
		statements = append(statements, variable.Statement())
	}

	return strings.Join(append(statements, queries...), "\n")
}

// Exec runs query for its side effects, such as a COPY to parquet.
func Exec(directory, query string) error {
	_, err := shell.Out(directory, nil, "duckdb", "-c", query)

	return err
}
