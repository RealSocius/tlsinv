package results

import "github.com/RealSocius/tlsinv/resolve/metrics"

func (collected *Collection) AddReliabilityBins(tag map[string]any, calibratorName, binning string, bins []metrics.Bin) {
	for _, current := range bins {
		collected.Reliability = append(collected.Reliability, withFields(tag, map[string]any{
			"calibrator": calibratorName,
			"binning":    binning,
			"lower":      current.Lower,
			"upper":      current.Upper,
			"n":          current.Count,
			"conf":       current.Confidence,
			"acc":        current.Accuracy,
		}))
	}
}
