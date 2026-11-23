package bootstrap

import (
	"maps"
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// ResamplingUnits groups test observations for resampling: each on its own,
// or all of one host together, hosts in sorted order.
func ResamplingUnits(testPart []model.Observation, unit string) [][]int {
	if unit == model.UnitObservation {
		return observationUnits(len(testPart))
	}

	return hostUnits(testPart)
}

func observationUnits(observationCount int) [][]int {
	units := make([][]int, observationCount)
	for i := range units {
		units[i] = []int{i}
	}

	return units
}

func hostUnits(testPart []model.Observation) [][]int {
	indicesByHost := map[string][]int{}
	for i, connection := range testPart {
		indicesByHost[connection.Host] = append(indicesByHost[connection.Host], i)
	}

	hosts := slices.Sorted(maps.Keys(indicesByHost))
	units := make([][]int, len(hosts))
	for i, host := range hosts {
		units[i] = indicesByHost[host]
	}

	return units
}
