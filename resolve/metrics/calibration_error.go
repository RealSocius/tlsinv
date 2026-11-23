package metrics

import (
	"fmt"
	"math"
)

// ReferenceBinCount is the bin count of the headline ECE and the reliability diagram.
const ReferenceBinCount = 15

// eceBinCounts are the bin counts ECE is reported for; 15 is the reference value
// of Guo et al. (2017), the others show how much the value depends on it.
var eceBinCounts = []int{5, 10, 15, 20, 30}

// ECEName names the ECE over binCount bins of the given binning.
func ECEName(binning string, binCount int) string {
	return fmt.Sprintf("ece_%s_%d", binning, binCount)
}

// ECE is Σ |B_m|/n · |acc(B_m) − conf(B_m)| (Guo et al. 2017).
func ECE(bins []Bin) float64 {
	total, weightedGapSum := 0, 0.0
	for _, current := range bins {
		total += current.Count
		weightedGapSum += float64(current.Count) * math.Abs(current.Accuracy-current.Confidence)
	}

	return weightedGapSum / float64(total)
}
