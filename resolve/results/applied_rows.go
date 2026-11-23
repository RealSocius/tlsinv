package results

import (
	"github.com/RealSocius/tlsinv/resolve/calibration"
	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/model"
)

// AppliedPredictionRows are the rows of one model's predictions of an
// unlabelled run, with the confidence under each fitted calibrator.
func AppliedPredictionRows(
	tag map[string]any,
	observations []model.Observation,
	predictions []classifier.Prediction,
	platt calibration.PlattScaling,
	isotonicRegression calibration.IsotonicRegression,
) []map[string]any {
	rows := make([]map[string]any, len(predictions))
	for i, predicted := range predictions {
		class, probability, logOdds := predicted.Top()
		rows[i] = withFields(tag, map[string]any{
			"host":       observations[i].Host,
			"t":          observations[i].Time,
			"ja4":        observations[i].Features[model.FeatureJA4],
			"ja4s":       observations[i].Features[model.FeatureJA4S],
			"port":       observations[i].Features[model.FeaturePort],
			"sni":        observations[i].Features[model.FeatureSNI],
			"pred":       class,
			"p":          probability,
			"q_platt":    platt.Map(logOdds),
			"q_isotonic": isotonicRegression.Map(logOdds),
			"log_odds":   calibration.ClampLogOdds(logOdds),
		})
	}

	return rows
}
