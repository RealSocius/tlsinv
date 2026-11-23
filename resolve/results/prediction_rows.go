package results

import "github.com/RealSocius/tlsinv/resolve/model"

func (collected *Collection) AddPredictions(
	tag map[string]any,
	calibratorName string,
	scored []model.ScoredObservation,
	testPart []model.Observation,
	seenJA4 map[string]bool,
) {
	for i, outcome := range scored {
		collected.Predictions = append(collected.Predictions, withFields(tag, map[string]any{
			"calibrator": calibratorName,
			"host":       outcome.Host,
			"t":          testPart[i].Time,
			"true":       outcome.Label,
			"pred":       outcome.Predicted,
			"q":          outcome.Confidence,
			"log_odds":   outcome.LogOdds,
			"correct":    outcome.Correct,
			"ja4_seen":   seenJA4[testPart[i].Features[model.FeatureJA4]],
		}))
	}
}
