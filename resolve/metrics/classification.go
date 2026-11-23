package metrics

import (
	"maps"
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

func Accuracy(scored []model.ScoredObservation) float64 {
	correctCount := 0
	for _, outcome := range scored {
		if outcome.Correct {
			correctCount++
		}
	}

	return float64(correctCount) / float64(len(scored))
}

// macroPrecisionRecall averages precision and recall over the true classes of the test part.
//
// Rules:
//   - a class is weighted by its existence, not by how often it connects;
//   - a class never predicted has precision 0.
func macroPrecisionRecall(scored []model.ScoredObservation) (precision, recall float64) {
	truePositives, predicted, actual := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for _, outcome := range scored {
		predicted[outcome.Predicted]++
		actual[outcome.Label]++
		if outcome.Correct {
			truePositives[outcome.Label]++
		}
	}

	for _, class := range slices.Sorted(maps.Keys(actual)) {
		recall += truePositives[class] / actual[class]
		if predicted[class] > 0 {
			precision += truePositives[class] / predicted[class]
		}
	}

	classCount := float64(len(actual))

	return precision / classCount, recall / classCount
}
