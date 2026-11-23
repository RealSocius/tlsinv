package metrics

import (
	"sort"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// CoveragePoint is the share of observations kept at confidence ≥ threshold
// and the accuracy among them.
type CoveragePoint struct {
	Threshold, Coverage, Accuracy float64
	Kept                          int
}

func AccuracyCoverage(scored []model.ScoredObservation, thresholds []float64) []CoveragePoint {
	if len(scored) == 0 {
		return nil
	}

	confidences, correctConfidences := sortedConfidences(scored)
	total := float64(len(scored))
	points := make([]CoveragePoint, len(thresholds))
	for i, threshold := range thresholds {
		kept := countAtLeast(confidences, threshold)
		points[i] = CoveragePoint{Threshold: threshold, Kept: kept, Coverage: float64(kept) / total}
		if kept > 0 {
			points[i].Accuracy = float64(countAtLeast(correctConfidences, threshold)) / float64(kept)
		}
	}

	return points
}

// sortedConfidences returns the confidences of all and of the right
// predictions, each in ascending order.
func sortedConfidences(scored []model.ScoredObservation) (confidences, correctConfidences []float64) {
	confidences = make([]float64, len(scored))
	for i, outcome := range scored {
		confidences[i] = outcome.Confidence
		if outcome.Correct {
			correctConfidences = append(correctConfidences, outcome.Confidence)
		}
	}

	sort.Float64s(confidences)
	sort.Float64s(correctConfidences)

	return confidences, correctConfidences
}

func countAtLeast(sorted []float64, threshold float64) int {
	return len(sorted) - sort.SearchFloat64s(sorted, threshold)
}

// CoverageThresholds are the confidences 0, 0.01, …, 1 of the accuracy-coverage curve.
func CoverageThresholds() []float64 {
	thresholds := make([]float64, 101)
	for i := range thresholds {
		thresholds[i] = float64(i) / 100
	}

	return thresholds
}
