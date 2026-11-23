package classifier

import (
	"maps"
	"math"
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// majority predicts the class seen most often with a complete combination of feature values.
//
// Rules:
//   - the confidence is that class's share of the combination in fitting;
//   - an unseen combination gets the uniform distribution.
type majority struct {
	features           []int
	classes            []string
	classCountsByValue map[string]map[string]float64
}

func fitMajority(observations []model.Observation, features []int) *majority {
	fitted := &majority{features: features, classCountsByValue: map[string]map[string]float64{}}
	seenClasses := map[string]bool{}
	for _, connection := range observations {
		combination := connection.FeatureKey(features)
		if fitted.classCountsByValue[combination] == nil {
			fitted.classCountsByValue[combination] = map[string]float64{}
		}

		fitted.classCountsByValue[combination][connection.Label]++
		seenClasses[connection.Label] = true
	}

	fitted.classes = slices.Sorted(maps.Keys(seenClasses))

	return fitted
}

func (fitted *majority) predict(connection model.Observation) Prediction {
	classCounts := fitted.classCountsByValue[connection.FeatureKey(fitted.features)]
	total := countTotal(classCounts)
	if total == 0 {
		return uniformPrediction(fitted.classes)
	}

	logPosteriors := make([]float64, len(fitted.classes))
	for i, class := range fitted.classes {
		logPosteriors[i] = math.Log(classCounts[class] / total)
	}

	return Prediction{Classes: fitted.classes, LogPosteriors: logPosteriors}
}

func uniformPrediction(classes []string) Prediction {
	logPosteriors := make([]float64, len(classes))
	for i := range logPosteriors {
		logPosteriors[i] = -math.Log(float64(len(classes)))
	}

	return Prediction{Classes: classes, LogPosteriors: logPosteriors}
}
