// Package calibration maps a model's top-1 log-odds to a confidence, fitted
// on the calibration part only.
package calibration

import (
	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/model"
)

// Calibrators applied to every model's top-1 log-odds.
const (
	None     = "none"
	Platt    = "platt"
	Isotonic = "isotonic"
)

var Names = []string{None, Platt, Isotonic}

type calibrator interface {
	Map(logOdds float64) float64
}

// uncalibrated is the model's own top-1 probability.
type uncalibrated struct{}

// Fit fits Platt scaling and isotonic regression on the top-1 log-odds of
// the calibration part and whether that class is right.
func Fit(calibrationPredictions []classifier.Prediction, calibrationPart []model.Observation) (PlattScaling, IsotonicRegression, error) {
	logOdds := make([]float64, len(calibrationPart))
	correct := make([]bool, len(calibrationPart))
	for i, predicted := range calibrationPredictions {
		class, _, topLogOdds := predicted.Top()
		logOdds[i], correct[i] = topLogOdds, class == calibrationPart[i].Label
	}

	platt, err := fitPlatt(logOdds, correct)
	if err != nil {
		return platt, IsotonicRegression{}, err
	}

	return platt, fitIsotonic(logOdds, correct), nil
}

func (uncalibrated) Map(logOdds float64) float64 { return sigmoid(logOdds) }
