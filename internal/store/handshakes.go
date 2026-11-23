package store

import (
	_ "embed"
	"time"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
)

//go:embed host_handshakes.sql
var hostHandshakesQuery string

// Handshake is one handshake of a processed run.
type Handshake struct {
	Time time.Time `json:"time"`
	Run  string    `json:"run"`
}

// Handshakes lists the handshakes from one host to destination, or of one
// service of it when ja4 is given, newest first.
func Handshakes(dataServer *server.Server, ip, destination, ja4 string) ([]Handshake, error) {
	var handshakeRows []struct {
		Time string `json:"time"`
		Run  string `json:"run"`
	}
	found, err := readHandshakes(dataServer, hostHandshakesQuery, &handshakeRows,
		duckdb.Variable{Name: "ip", Value: ip},
		duckdb.Variable{Name: "dst", Value: destination},
		duckdb.Variable{Name: "ja4", Value: ja4},
	)
	if err != nil || !found {
		return nil, err
	}

	handshakes := make([]Handshake, 0, len(handshakeRows))
	for _, handshakeRow := range handshakeRows {
		handshakeTime, err := time.Parse(time.RFC3339, handshakeRow.Time)
		if err != nil {
			return nil, err
		}

		handshakes = append(handshakes, Handshake{Time: handshakeTime, Run: handshakeRow.Run})
	}

	return handshakes, nil
}
