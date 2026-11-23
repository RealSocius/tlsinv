package calibration

import "math"

func sigmoid(logOdds float64) float64 {
	if logOdds >= 0 {
		return 1 / (1 + math.Exp(-logOdds))
	}

	exponential := math.Exp(logOdds)

	return exponential / (1 + exponential)
}

// ClampLogOdds replaces an infinite log-odds, from a single possible class or
// a count of zero, by a finite bound far beyond any value a smoothed model reaches.
func ClampLogOdds(logOdds float64) float64 {
	const bound = 1000
	return math.Max(-bound, math.Min(bound, logOdds))
}
