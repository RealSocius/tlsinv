// Package metrics measures scored test observations: calibration error,
// Brier scores, precision, recall and accuracy against coverage.
package metrics

import (
	"math"
	"slices"
	"sort"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// Binnings of the reliability diagram and the ECE.
const (
	BinningWidth = "width"
	BinningMass  = "mass"
)

// Bin is one bin of a reliability diagram.
type Bin struct {
	Lower, Upper         float64
	Count                int
	Confidence, Accuracy float64
}

// EqualWidth bins confidences into binCount bins of equal width on [0, 1].
func EqualWidth(scored []model.ScoredObservation, binCount int) []Bin {
	bins := make([]Bin, binCount)
	for i := range bins {
		bins[i].Lower, bins[i].Upper = float64(i)/float64(binCount), float64(i+1)/float64(binCount)
	}

	for _, outcome := range scored {
		i := int(outcome.Confidence * float64(binCount))
		if i == binCount {
			i--
		}

		addToBin(&bins[i], outcome)
	}

	return averageBins(bins)
}

// EqualMass bins confidences into binCount bins of (nearly) equal count;
// equal confidences stay in one bin.
func EqualMass(scored []model.ScoredObservation, binCount int) []Bin {
	sorted := slices.Clone(scored)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Confidence < sorted[j].Confidence })

	binSize := int(math.Ceil(float64(len(sorted)) / float64(binCount)))
	var bins []Bin
	for start := 0; start < len(sorted); {
		end := pastTies(sorted, min(len(sorted), start+binSize))
		bins = append(bins, massBin(sorted[start:end]))
		start = end
	}

	return averageBins(bins)
}

// pastTies moves end past every confidence equal to the one just before it.
func pastTies(sorted []model.ScoredObservation, end int) int {
	for end < len(sorted) && sorted[end].Confidence == sorted[end-1].Confidence {
		end++
	}

	return end
}

func massBin(outcomes []model.ScoredObservation) Bin {
	summed := Bin{Lower: outcomes[0].Confidence, Upper: outcomes[len(outcomes)-1].Confidence}
	for _, outcome := range outcomes {
		addToBin(&summed, outcome)
	}

	return summed
}

// addToBin sums one outcome into the bin; averageBins turns the sums into means.
func addToBin(target *Bin, outcome model.ScoredObservation) {
	target.Count++
	target.Confidence += outcome.Confidence
	if outcome.Correct {
		target.Accuracy++
	}
}

func averageBins(bins []Bin) []Bin {
	for i := range bins {
		if bins[i].Count > 0 {
			bins[i].Confidence /= float64(bins[i].Count)
			bins[i].Accuracy /= float64(bins[i].Count)
		}
	}

	return bins
}
