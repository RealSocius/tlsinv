package results

import (
	"github.com/RealSocius/tlsinv/resolve/calibration"
	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/model"
)

func (collected *Collection) AddCalibration(
	tag map[string]any,
	calibrationPredictions []classifier.Prediction,
	calibrationPart []model.Observation,
) {
	for i, predicted := range calibrationPredictions {
		class, probability, logOdds := predicted.Top()
		collected.Calibration = append(collected.Calibration, withFields(tag, map[string]any{
			"host":     calibrationPart[i].Host,
			"t":        calibrationPart[i].Time,
			"true":     calibrationPart[i].Label,
			"pred":     class,
			"p":        probability,
			"log_odds": calibration.ClampLogOdds(logOdds),
			"correct":  class == calibrationPart[i].Label,
		}))
	}
}
