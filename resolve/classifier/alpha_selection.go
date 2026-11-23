package classifier

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// alphaGrid are the smoothing values tried on the fit part.
var alphaGrid = []float64{1e-6, 1e-5, 1e-4, 0.001, 0.01, 0.1, 0.5, 1, 2}

// selectAlpha chooses the smoothing without touching the calibration or test part.
//
// Steps:
//   - fits on the earlier half of the fit part in time;
//   - scores the mean log probability of the true class on the later half;
//   - keeps the best alpha of the grid, the first on a tie;
//   - counts in unscored an observation whose class the earlier half lacks,
//     which has no probability to score.
func selectAlpha(
	fitPart []model.Observation,
	features []int,
	weighted bool,
) (best float64, scores map[float64]float64, unscored int, err error) {
	byTime := slices.Clone(fitPart)
	sort.SliceStable(byTime, func(i, j int) bool { return byTime[i].Time < byTime[j].Time })
	early, late := byTime[:len(byTime)/2], byTime[len(byTime)/2:]
	if len(early) == 0 || len(late) == 0 {
		return 0, nil, 0, fmt.Errorf("the fit part has %d observations, too few to choose alpha", len(fitPart))
	}

	scores = map[float64]float64{}
	bestScore := math.Inf(-1)
	for _, candidate := range alphaGrid {
		var logProbabilitySum float64
		var scoredCount int
		logProbabilitySum, scoredCount, unscored = trueClassLogProbability(fitNaiveBayes(early, features, candidate, weighted), late)
		if scoredCount == 0 {
			return 0, nil, unscored, errors.New("no observation of the later fit half has a class seen in the earlier half")
		}

		scores[candidate] = logProbabilitySum / float64(scoredCount)
		if scores[candidate] > bestScore {
			best, bestScore = candidate, scores[candidate]
		}
	}

	return best, scores, unscored, nil
}

// trueClassLogProbability sums the log probability of the true class over the
// observations whose class the model knows, and counts both kinds.
func trueClassLogProbability(fitted *naiveBayes, observations []model.Observation) (logProbabilitySum float64, scoredCount, unscored int) {
	for _, connection := range observations {
		logProbability, ok := logProbabilityOf(fitted.predict(connection), connection.Label)
		if !ok {
			unscored++
			continue
		}

		logProbabilitySum += logProbability
		scoredCount++
	}

	return logProbabilitySum, scoredCount, unscored
}

func logProbabilityOf(predicted Prediction, class string) (float64, bool) {
	position := slices.Index(predicted.Classes, class)
	if position < 0 {
		return 0, false
	}

	return predicted.LogPosteriors[position], true
}
