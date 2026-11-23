package calibration

import (
	"math"

	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/model"
)

// ScoreAll scores every test prediction under each calibrator.
func ScoreAll(
	testPart []model.Observation,
	testPredictions []classifier.Prediction,
	platt PlattScaling,
	isotonicRegression IsotonicRegression,
) map[string][]model.ScoredObservation {
	calibratorByName := map[string]calibrator{
		None:     uncalibrated{},
		Platt:    platt,
		Isotonic: isotonicRegression,
	}

	scored := make(map[string][]model.ScoredObservation, len(Names))
	for _, calibratorName := range Names {
		scored[calibratorName] = scoreUnder(testPart, testPredictions, calibratorByName[calibratorName])
	}

	return scored
}

func scoreUnder(
	testPart []model.Observation,
	testPredictions []classifier.Prediction,
	confidenceCalibrator calibrator,
) []model.ScoredObservation {
	scored := make([]model.ScoredObservation, len(testPredictions))
	for i, predicted := range testPredictions {
		scored[i] = score(testPart[i], predicted, confidenceCalibrator)
	}

	return scored
}

// score rescales the model's distribution around the calibrated top-1 confidence.
//
// Steps:
//   - the top-1 class carries the calibrated confidence;
//   - the other classes share the rest in their original proportions.
func score(connection model.Observation, predicted classifier.Prediction, confidenceCalibrator calibrator) model.ScoredObservation {
	class, topProbability, topLogOdds := predicted.Top()
	confidence := confidenceCalibrator.Map(topLogOdds)
	otherClassCount := len(predicted.Classes) - 1
	scale := 0.0
	if topProbability < 1 {
		scale = (1 - confidence) / (1 - topProbability)
	}

	scored := model.ScoredObservation{
		Host:                  connection.Host,
		Label:                 connection.Label,
		Predicted:             class,
		LogOdds:               ClampLogOdds(topLogOdds),
		Confidence:            confidence,
		Correct:               class == connection.Label,
		SquaredProbabilitySum: confidence * confidence,
	}
	for i, otherClass := range predicted.Classes {
		if otherClass == class {
			continue
		}

		classProbability := math.Exp(predicted.LogPosteriors[i]) * scale
		if topProbability >= 1 {
			classProbability = (1 - confidence) / float64(otherClassCount)
		}

		scored.SquaredProbabilitySum += classProbability * classProbability
		if otherClass == connection.Label {
			scored.TrueClassProbability = classProbability
		}
	}

	if scored.Correct {
		scored.TrueClassProbability = confidence
	}

	return scored
}
