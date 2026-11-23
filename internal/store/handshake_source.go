package store

import (
	_ "embed"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/run"
)

var (
	//go:embed handshakes_ssl.sql
	handshakesSSL string
	//go:embed handshakes_without_labels.sql
	handshakesWithoutLabels string
	//go:embed handshakes_with_labels.sql
	handshakesWithLabels string
)

// readHandshakes decodes the JSON rows of query over the view handshakes into
// rows; found is false when the server has nothing processed yet.
func readHandshakes(dataServer *server.Server, query string, rows any, variables ...duckdb.Variable) (found bool, err error) {
	statements, err := handshakeQuery(dataServer, query, variables...)
	if err != nil || statements == "" {
		return false, err
	}

	return true, duckdb.JSON(pipeline.LocationOf(dataServer).DataDirectory(), statements, rows)
}

// handshakeQuery prepares query to read the view handshakes.
//
// Returns:
//   - the statements: variables, the view of one row per handshake across the
//     server's processed runs, then query.
//   - empty when nothing is processed yet.
func handshakeQuery(dataServer *server.Server, query string, variables ...duckdb.Variable) (string, error) {
	dataDirectory := pipeline.LocationOf(dataServer).DataDirectory()
	sslFiles, err := filepath.Glob(filepath.Join(dataDirectory, "*", run.SSL))
	if err != nil || len(sslFiles) == 0 {
		return "", err
	}

	labelledFiles, err := filepath.Glob(filepath.Join(dataDirectory, "*", run.Labelled))
	if err != nil {
		return "", err
	}

	labelling := handshakesWithoutLabels
	if len(labelledFiles) > 0 {
		labelling = handshakesWithLabels
	}

	variables = append(variables,
		duckdb.Variable{Name: "ssl", Value: run.SSL},
		duckdb.Variable{Name: "labelled", Value: run.Labelled},
	)
	return duckdb.Script(variables, handshakesSSL, labelling, query), nil
}
