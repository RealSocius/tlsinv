package metrics

import "github.com/RealSocius/tlsinv/resolve/model"

// PointMetrics are the statistics reported without an interval; the
// headline ones, ECE with 15 bins among them, are bootstrapped.
func PointMetrics(scored []model.ScoredObservation) map[string]float64 {
	metricValues := map[string]float64{"n": float64(len(scored))}
	for _, binCount := range eceBinCounts {
		if binCount != ReferenceBinCount {
			metricValues[ECEName(BinningWidth, binCount)] = ECE(EqualWidth(scored, binCount))
		}
	}

	decomposition := decompose(scored, EqualWidth(scored, ReferenceBinCount))
	metricValues["brier_reliability"] = decomposition.reliability
	metricValues["brier_resolution"] = decomposition.resolution
	metricValues["brier_uncertainty"] = decomposition.uncertainty
	metricValues["brier_within"] = decomposition.within
	metricValues["precision_macro"], metricValues["recall_macro"] = macroPrecisionRecall(scored)

	return metricValues
}
