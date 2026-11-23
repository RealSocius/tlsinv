package model

import "github.com/RealSocius/tlsinv/run"

// SavedModel is everything needed to rebuild the fitted models and calibrators exactly.
//
// Fields:
//   - Fit, Calibrate: the lab's fit and calibration observations.
//   - Level, Window, Alpha: how they were cut and smoothed.
//
// Applying a model refits from them, so a run elsewhere needs no labels.
type SavedModel struct {
	Run       string        `json:"run"`
	Code      run.Code      `json:"tlsinv"`
	Level     string        `json:"level"`
	Window    string        `json:"window"`
	Alpha     float64       `json:"alpha_fixed"`
	Fit       []Observation `json:"fit"`
	Calibrate []Observation `json:"calibrate"`
}
