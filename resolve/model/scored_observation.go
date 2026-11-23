package model

// ScoredObservation is one test observation under one model and calibrator.
//
// Fields:
//   - LogOdds: the model's top-1 log-odds, clamped to a finite bound.
//   - Confidence: the calibrated confidence q of the top-1 class.
//   - Correct: whether the top-1 class is the true one.
//   - TrueClassProbability, SquaredProbabilitySum: what the multiclass
//     Brier score needs.
type ScoredObservation struct {
	Host                  string
	Label                 string
	Predicted             string
	LogOdds               float64
	Confidence            float64
	Correct               bool
	TrueClassProbability  float64
	SquaredProbabilitySum float64
}
