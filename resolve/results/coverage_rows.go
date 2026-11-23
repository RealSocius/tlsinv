package results

import "github.com/RealSocius/tlsinv/resolve/metrics"

func (collected *Collection) AddCoverage(tag map[string]any, calibratorName string, points []metrics.CoveragePoint) {
	for _, point := range points {
		collected.Coverage = append(collected.Coverage, withFields(tag, map[string]any{
			"calibrator": calibratorName,
			"tau":        point.Threshold,
			"coverage":   point.Coverage,
			"accuracy":   point.Accuracy,
			"kept":       point.Kept,
		}))
	}
}
