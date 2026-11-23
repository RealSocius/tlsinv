package component

import (
	"fmt"

	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

// ScopeRow is whether the edge stays internal, and its class.
func ScopeRow(edge topology.Edge) string {
	return draw.Dim.Render(topology.Scope(edge.Internal) + " · class " + edge.Class)
}

// ConnectionRows are where an edge goes and the client fingerprint it used.
func ConnectionRows(edge topology.Edge) []string {
	return []string{
		"address      " + addressText(edge),
		"server name  " + edge.SNI,
		"fingerprint  " + edge.JA4,
		draw.Dim.Render("             " + edge.Client.String()),
	}
}

func addressText(edge topology.Edge) string {
	if edge.Addresses > 1 {
		return fmt.Sprintf("%s and %d more (one name, several addresses)", edge.To, edge.Addresses-1)
	}

	return edge.To
}
