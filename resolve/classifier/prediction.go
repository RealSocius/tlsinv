package classifier

import "math"

// Prediction holds a normalised log posterior per class, so the top-1
// log-odds never pass through a probability already rounded to 1.
type Prediction struct {
	Classes       []string
	LogPosteriors []float64
}

// Top is the most probable class, the lexically first on a tie, its
// probability and its log-odds ln(p/(1-p)), computed from the log posteriors.
func (predicted Prediction) Top() (class string, probability, logOdds float64) {
	best := 0
	for i := range predicted.LogPosteriors {
		if predicted.LogPosteriors[i] > predicted.LogPosteriors[best] || predicted.LogPosteriors[i] == predicted.LogPosteriors[best] && predicted.Classes[i] < predicted.Classes[best] {
			best = i
		}
	}

	restLogSum := math.Inf(-1)
	for i, logPosterior := range predicted.LogPosteriors {
		if i != best {
			restLogSum = logAdd(restLogSum, logPosterior)
		}
	}

	return predicted.Classes[best], math.Exp(predicted.LogPosteriors[best]), predicted.LogPosteriors[best] - restLogSum
}

func normalise(classes []string, logPosteriors []float64) Prediction {
	logTotal := math.Inf(-1)
	for _, logPosterior := range logPosteriors {
		logTotal = logAdd(logTotal, logPosterior)
	}

	normalised := make([]float64, len(logPosteriors))
	for i, logPosterior := range logPosteriors {
		normalised[i] = logPosterior - logTotal
	}

	return Prediction{Classes: classes, LogPosteriors: normalised}
}

// logAdd is ln(e^first + e^second) without overflow.
func logAdd(first, second float64) float64 {
	if math.IsInf(first, -1) {
		return second
	}

	if math.IsInf(second, -1) {
		return first
	}

	if first < second {
		first, second = second, first
	}

	return first + math.Log1p(math.Exp(second-first))
}
