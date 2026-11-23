package classifier

import "github.com/RealSocius/tlsinv/resolve/model"

func labelCounts(observations []model.Observation) map[string]float64 {
	counts := map[string]float64{}
	for _, connection := range observations {
		counts[connection.Label]++
	}

	return counts
}

func classCountsByValue(observations []model.Observation, feature int) map[string]map[string]float64 {
	counts := map[string]map[string]float64{}
	for _, connection := range observations {
		value := connection.Features[feature]
		if counts[value] == nil {
			counts[value] = map[string]float64{}
		}

		counts[value][connection.Label]++
	}

	return counts
}

// countTotal sums whole-number counts, exact in any order.
func countTotal(counts map[string]float64) float64 {
	total := 0.0
	for _, count := range counts {
		total += count
	}

	return total
}
