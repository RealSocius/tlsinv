package classifier

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// naiveBayes is the weighted model P(c|x) ∝ Π_f P(x_f|c)^w_f with a uniform
// prior and Lidstone smoothing.
//
// Fields:
//   - alpha: the Lidstone smoothing added to every count.
//   - valueCounts: per feature, value, then class, the fit observations.
//   - valueCardinality: per feature, the distinct values plus one for "not
//     seen in fitting", so a smoothed probability is left for it and the
//     distribution still sums to one.
type naiveBayes struct {
	features         []int
	classes          []string
	alpha            float64
	weights          []float64
	valueCounts      []map[string]map[string]float64
	classCounts      map[string]float64
	valueCardinality []int
}

// fitReportedNaiveBayes fits naive Bayes with the fixed alpha, or the one
// selectAlpha chooses when it is 0, and returns the choice as fit report entries.
func fitReportedNaiveBayes(
	fitPart []model.Observation,
	features []int,
	fixedAlpha float64,
	weighted bool,
) (*naiveBayes, map[string]any, error) {
	alpha, scores, unscored := fixedAlpha, map[float64]float64{}, 0
	if fixedAlpha == 0 {
		var err error
		if alpha, scores, unscored, err = selectAlpha(fitPart, features, weighted); err != nil {
			return nil, nil, err
		}
	}

	fitted := fitNaiveBayes(fitPart, features, alpha, weighted)
	weights := map[string]float64{}
	for i, feature := range features {
		weights[model.FeatureNames[feature]] = fitted.weights[i]
	}

	alphaScores := map[string]float64{}
	for candidate, score := range scores {
		alphaScores[fmt.Sprint(candidate)] = score
	}

	return fitted, map[string]any{
		"alpha":              alpha,
		"alpha_scores":       alphaScores,
		"alpha_unscored":     unscored,
		"weights":            weights,
		"alpha_at_grid_edge": fixedAlpha == 0 && (alpha == alphaGrid[0] || alpha == alphaGrid[len(alphaGrid)-1]),
	}, nil
}

// fitNaiveBayes counts the fit observations per feature value and class and
// weighs each feature by its gain ratio, or by 1 when not weighted.
func fitNaiveBayes(observations []model.Observation, features []int, alpha float64, weighted bool) *naiveBayes {
	fitted := &naiveBayes{
		features:         features,
		alpha:            alpha,
		weights:          make([]float64, len(features)),
		valueCounts:      make([]map[string]map[string]float64, len(features)),
		classCounts:      labelCounts(observations),
		valueCardinality: make([]int, len(features)),
	}
	fitted.classes = slices.Sorted(maps.Keys(fitted.classCounts))

	total := float64(len(observations))
	for i, feature := range features {
		fitted.valueCounts[i] = classCountsByValue(observations, feature)
		fitted.valueCardinality[i] = len(fitted.valueCounts[i]) + 1
		fitted.weights[i] = 1.0
		if weighted {
			fitted.weights[i] = gainRatio(fitted.valueCounts[i], fitted.classCounts, total)
		}
	}

	return fitted
}

func (fitted *naiveBayes) predict(connection model.Observation) Prediction {
	logPosteriors := make([]float64, len(fitted.classes))
	for k, class := range fitted.classes {
		logPosteriors[k] = fitted.classLogLikelihood(connection, class)
	}

	return normalise(fitted.classes, logPosteriors)
}

// classLogLikelihood is Σ_f w_f · ln P(x_f|c), summed in feature order.
func (fitted *naiveBayes) classLogLikelihood(connection model.Observation, class string) float64 {
	logLikelihood := 0.0
	for i, feature := range fitted.features {
		count := fitted.valueCounts[i][connection.Features[feature]][class]
		logLikelihood += fitted.weights[i] * math.Log((count+fitted.alpha)/(fitted.classCounts[class]+fitted.alpha*float64(fitted.valueCardinality[i])))
	}

	return logLikelihood
}
