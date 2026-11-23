package classifier

import (
	"maps"
	"math"
	"slices"
)

// gainRatio is the information gain of the feature about the label, divided
// by the feature's own entropy (Anderson & McGrew 2020, after Zhang & Sheng 2004).
//
// Rules:
//   - keys are summed in sorted order, so results repeat to the last bit;
//   - a feature with a single value carries nothing and weighs 0.
func gainRatio(classCountsByValue map[string]map[string]float64, labelCounts map[string]float64, total float64) float64 {
	conditional, splitInformation := 0.0, 0.0
	for _, value := range slices.Sorted(maps.Keys(classCountsByValue)) {
		classCounts := classCountsByValue[value]
		valueTotal := countTotal(classCounts)
		conditional += valueTotal / total * entropy(classCounts, valueTotal)
		splitInformation -= valueTotal / total * math.Log2(valueTotal/total)
	}

	if splitInformation == 0 {
		return 0
	}

	return (entropy(labelCounts, total) - conditional) / splitInformation
}

func entropy(counts map[string]float64, total float64) float64 {
	information := 0.0
	for _, key := range slices.Sorted(maps.Keys(counts)) {
		if count := counts[key]; count > 0 {
			information -= count / total * math.Log2(count/total)
		}
	}

	return information
}
