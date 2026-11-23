// Package classifier fits the models of every regime and predicts with them.
package classifier

import (
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// Models fitted in every regime.
const (
	NaiveBayes           = "nb"
	NaiveBayesUnweighted = "nb-w1"
	Majority             = "majority"
	Boost                = "boost"
)

var Names = []string{NaiveBayes, NaiveBayesUnweighted, Majority, Boost}

type predictor interface {
	predict(connection model.Observation) Prediction
}

// FitAndPredict fits one model on fitPart and predicts the calibration and test observations.
//
// Returns:
//   - both prediction lists;
//   - the fit report for config.json.
func FitAndPredict(
	name string,
	fitPart, calibrationPart, testPart []model.Observation,
	features []int,
	fixedAlpha float64,
) (calibrationPredictions, testPredictions []Prediction, fitReport map[string]any, err error) {
	fitReport = map[string]any{}
	var fitted predictor
	switch name {
	case NaiveBayes, NaiveBayesUnweighted:
		if fitted, fitReport, err = fitReportedNaiveBayes(fitPart, features, fixedAlpha, name == NaiveBayes); err != nil {
			return nil, nil, nil, err
		}
	case Majority:
		fitted = fitMajority(fitPart, features)
	case Boost:
		boostPredictions, versions, err := boost(fitPart, slices.Concat(calibrationPart, testPart), features)
		if err != nil {
			return nil, nil, nil, err
		}

		fitReport["versions"] = versions

		return boostPredictions[:len(calibrationPart)], boostPredictions[len(calibrationPart):], fitReport, nil
	}

	return predictAll(fitted, calibrationPart), predictAll(fitted, testPart), fitReport, nil
}

func predictAll(fitted predictor, observations []model.Observation) []Prediction {
	predictions := make([]Prediction, len(observations))
	for i, connection := range observations {
		predictions[i] = fitted.predict(connection)
	}

	return predictions
}
