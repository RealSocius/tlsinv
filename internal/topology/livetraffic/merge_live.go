package livetraffic

import (
	"slices"

	"github.com/RealSocius/tlsinv/internal/topology/classify"
	"github.com/RealSocius/tlsinv/internal/topology/model"
)

func MergeLive(classes model.Classes, processed []model.Edge, live []model.LiveEdge) []model.Edge {
	have := map[string]bool{}
	for _, edge := range processed {
		have[edge.AddressCallKey()] = true
	}

	merged := slices.Clone(processed)
	for _, liveEdge := range live {
		if !have[liveEdge.AddressCallKey()] {
			merged = append(merged, liveEdge.Edge)
		}
	}
	classify.SortEdges(classes, merged)

	return merged
}
