package store

import (
	_ "embed"
	"time"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
)

//go:embed edges.sql
var edgesQuery string

// connectionRow is one row of edges.sql.
type connectionRow struct {
	IP          string   `json:"ip"`
	Destination string   `json:"dst"`
	Addresses   int      `json:"addresses"`
	SNI         string   `json:"sni"`
	JA4         string   `json:"ja4"`
	Handshakes  int      `json:"handshakes"`
	First       string   `json:"first"`
	Last        string   `json:"last"`
	Processes   []string `json:"processes"`
	Earliest    string   `json:"earliest"`
}

// Edges lists the server's connections from its processed runs, most
// important class first.
func Edges(classes topology.Classes, dataServer *server.Server) ([]topology.Edge, error) {
	var connectionRows []connectionRow
	found, err := readHandshakes(dataServer, edgesQuery, &connectionRows)
	if err != nil || !found {
		return nil, err
	}

	known, err := KnownHosts(dataServer)
	if err != nil {
		return nil, err
	}

	edges := make([]topology.Edge, 0, len(connectionRows))
	for _, connection := range connectionRows {
		edge, err := connection.edge(classes, dataServer, known)
		if err != nil {
			return nil, err
		}

		edges = append(edges, edge)
	}

	topology.SortEdges(classes, edges)

	return edges, nil
}

// edge names and classifies the connection.
func (connection connectionRow) edge(classes topology.Classes, dataServer *server.Server, known map[string]string) (topology.Edge, error) {
	first, err := time.Parse(time.RFC3339, connection.First)
	if err != nil {
		return topology.Edge{}, err
	}

	last, err := time.Parse(time.RFC3339, connection.Last)
	if err != nil {
		return topology.Edge{}, err
	}

	earliest, err := time.Parse(time.RFC3339, connection.Earliest)
	if err != nil {
		return topology.Edge{}, err
	}

	edge := topology.Edge{
		Server:     dataServer.Name,
		From:       connection.IP,
		FromName:   DisplayName(dataServer, known, connection.IP),
		To:         connection.Destination,
		ToName:     DisplayName(dataServer, known, connection.Destination),
		SNI:        connection.SNI,
		Addresses:  connection.Addresses,
		JA4:        connection.JA4,
		Client:     topology.ParseJA4(connection.JA4),
		Processes:  connection.Processes,
		Handshakes: connection.Handshakes,
		First:      first,
		Last:       last,
		Internal:   topology.Internal(connection.Destination, known),
	}
	edge.Class = classes.Classify(edge.Internal, edge.SNI)
	edge.New = time.Since(first) < topology.NewWindow && first.Sub(earliest) > topology.NewWindow

	return edge, nil
}
