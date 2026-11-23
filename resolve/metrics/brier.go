package metrics

import "github.com/RealSocius/tlsinv/resolve/model"

// murphy decomposes the Brier score over the given bins.
//
// Fields:
//   - reliability, resolution, uncertainty: the three terms of the decomposition.
//   - within: the remainder, the spread of confidences inside the bins; with
//     confidences binned the three terms do not sum exactly to the Brier score.
type murphy struct {
	reliability, resolution, uncertainty, within float64
}

// Brier is the mean squared error of the top-1 confidence against whether
// the top-1 class is right.
func Brier(scored []model.ScoredObservation) float64 {
	squaredErrorSum := 0.0
	for _, outcome := range scored {
		correctValue := 0.0
		if outcome.Correct {
			correctValue = 1
		}

		squaredErrorSum += (outcome.Confidence - correctValue) * (outcome.Confidence - correctValue)
	}

	return squaredErrorSum / float64(len(scored))
}

func decompose(scored []model.ScoredObservation, bins []Bin) murphy {
	total := float64(len(scored))
	overallAccuracy := Accuracy(scored)
	var decomposition murphy
	for _, current := range bins {
		weight := float64(current.Count) / total
		decomposition.reliability += weight * (current.Confidence - current.Accuracy) * (current.Confidence - current.Accuracy)
		decomposition.resolution += weight * (current.Accuracy - overallAccuracy) * (current.Accuracy - overallAccuracy)
	}

	decomposition.uncertainty = overallAccuracy * (1 - overallAccuracy)
	decomposition.within = Brier(scored) - (decomposition.reliability - decomposition.resolution + decomposition.uncertainty)

	return decomposition
}

// MulticlassBrier is Brier's (1950) score over all classes,
// Σ_k (p_k − y_k)², averaged over observations.
func MulticlassBrier(scored []model.ScoredObservation) float64 {
	sum := 0.0
	for _, outcome := range scored {
		sum += outcome.SquaredProbabilitySum - 2*outcome.TrueClassProbability + 1
	}

	return sum / float64(len(scored))
}
