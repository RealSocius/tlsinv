package topomap

import (
	"time"

	"github.com/RealSocius/tlsinv/internal/topology"
)

// mapEdges is the live minute while a run is recording, the processed runs
// otherwise or when chosen.
func (tab Tab) mapEdges(
	classes topology.Classes,
	liveEdges *topology.LiveEdges,
	processedEdges map[string][]topology.Edge,
) ([]topology.Edge, string) {
	if !tab.showProcessed {
		if lastMinute := lastMinuteEdges(classes, liveEdges); len(lastMinute) > 0 {
			return lastMinute, "live, last minute"
		}
	}

	var processed []topology.Edge
	for _, edges := range processedEdges {
		processed = append(processed, edges...)
	}
	topology.SortEdges(classes, processed)

	return processed, "processed runs"
}

// lastMinuteEdges are the live edges of the last minute, counted over it.
func lastMinuteEdges(classes topology.Classes, liveEdges *topology.LiveEdges) []topology.Edge {
	var edges []topology.Edge
	for _, edge := range liveEdges.Edges(classes, time.Now()) {
		if edge.InWindow > 0 {
			edge.Handshakes = edge.InWindow
			edges = append(edges, edge.Edge)
		}
	}

	return edges
}
