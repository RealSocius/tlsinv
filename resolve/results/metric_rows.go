package results

import "github.com/RealSocius/tlsinv/resolve/bootstrap"

func (collected *Collection) AddPointMetrics(tag map[string]any, calibratorName string, metricValues map[string]float64) {
	for metric, value := range metricValues {
		collected.Metrics = append(collected.Metrics, withFields(tag, map[string]any{
			"calibrator": calibratorName,
			"metric":     metric,
			"estimate":   value,
		}))
	}
}

// AddIntervals adds one row per bootstrapped statistic.
func (collected *Collection) AddIntervals(
	tag map[string]any,
	names []bootstrap.StatisticName,
	intervals []bootstrap.Interval,
	unit string,
) {
	for i, statistic := range intervals {
		collected.Metrics = append(collected.Metrics, withFields(tag, map[string]any{
			"calibrator":    names[i].Calibrator,
			"metric":        names[i].Metric,
			"estimate":      statistic.Estimate,
			"percentile_lo": statistic.PercentileLower,
			"percentile_hi": statistic.PercentileUpper,
			"bca_lo":        nanToNil(statistic.BCaLower),
			"bca_hi":        nanToNil(statistic.BCaUpper),
			"resamples":     statistic.Resamples,
			"unit":          unit,
		}))
	}
}
