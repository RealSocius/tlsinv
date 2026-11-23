package dataset

import (
	"fmt"
	"slices"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// WithoutClasses drops the holdout classes from the fit and calibration parts.
func WithoutClasses(fitPart, calibrationPart []model.Observation, classes []string) ([]model.Observation, []model.Observation, error) {
	if len(classes) == 0 {
		return fitPart, calibrationPart, nil
	}

	fitPart, calibrationPart = withoutLabels(fitPart, classes), withoutLabels(calibrationPart, classes)
	if len(fitPart) == 0 || len(calibrationPart) == 0 {
		return nil, nil, fmt.Errorf("holding out %v leaves an empty fit or calibration part", classes)
	}

	return fitPart, calibrationPart, nil
}

func withoutLabels(observations []model.Observation, classes []string) []model.Observation {
	var kept []model.Observation
	for _, connection := range observations {
		if !slices.Contains(classes, connection.Label) {
			kept = append(kept, connection)
		}
	}

	return kept
}
