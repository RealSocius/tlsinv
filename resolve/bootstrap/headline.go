// Package bootstrap puts percentile and BCa intervals on the headline
// statistics by resampling the test part.
package bootstrap

import (
	"github.com/RealSocius/tlsinv/resolve/calibration"
	"github.com/RealSocius/tlsinv/resolve/metrics"
	"github.com/RealSocius/tlsinv/resolve/model"
)

// intervalLevel is the coverage of every reported interval.
const intervalLevel = 0.95

const (
	accuracy        = "accuracy"
	brier           = "brier"
	multiclassBrier = "brier_multiclass"
)

var (
	widthECE = metrics.ECEName(metrics.BinningWidth, metrics.ReferenceBinCount)
	massECE  = metrics.ECEName(metrics.BinningMass, metrics.ReferenceBinCount)
)

// headlineMetrics are bootstrapped for every calibrator, in this column order.
var headlineMetrics = []string{accuracy, widthECE, massECE, brier, multiclassBrier}

// pairedMetrics are bootstrapped as differences between two calibrators.
var pairedMetrics = []string{widthECE, brier, multiclassBrier}

var calibratorPairs = [][2]string{
	{calibration.None, calibration.Platt},
	{calibration.None, calibration.Isotonic},
	{calibration.Platt, calibration.Isotonic},
}

// StatisticName is one bootstrapped statistic: a metric under one calibrator,
// or the difference under a pair of calibrators named "first-second".
type StatisticName struct {
	Calibrator, Metric string
}

// headlineStatistics computes the bootstrapped statistics on one resample of
// the test observations scored under each calibrator.
type headlineStatistics struct {
	scored map[string][]model.ScoredObservation
}

// Headline returns intervals for the headline and paired statistics, all from
// the same resamples, and the statistic names in the same order.
func Headline(
	scored map[string][]model.ScoredObservation,
	units [][]int,
	resamples int,
	seed uint64,
) ([]StatisticName, []Interval) {
	statistics := headlineStatistics{scored: scored}

	return statisticNames(), bootstrap(units, statistics.compute, resamples, seed, intervalLevel)
}

func statisticCount() int {
	return len(calibration.Names)*len(headlineMetrics) + len(pairedMetrics)*len(calibratorPairs)
}

// statisticNames are the names of the values compute returns, in its order.
func statisticNames() []StatisticName {
	names := make([]StatisticName, 0, statisticCount())
	for _, calibratorName := range calibration.Names {
		names = append(names, headlineNames(calibratorName)...)
	}

	for _, metric := range pairedMetrics {
		names = append(names, pairedNames(metric)...)
	}

	return names
}

func headlineNames(calibratorName string) []StatisticName {
	names := make([]StatisticName, len(headlineMetrics))
	for i, metric := range headlineMetrics {
		names[i] = StatisticName{Calibrator: calibratorName, Metric: metric}
	}

	return names
}

func pairedNames(metric string) []StatisticName {
	names := make([]StatisticName, len(calibratorPairs))
	for i, pair := range calibratorPairs {
		names[i] = StatisticName{Calibrator: pair[0] + "-" + pair[1], Metric: metric}
	}

	return names
}

// compute returns the statistics of the observations at resampleIndices in
// the order of statisticNames.
func (statistics headlineStatistics) compute(resampleIndices []int) []float64 {
	valuesByCalibrator := make(map[string]map[string]float64, len(calibration.Names))
	values := make([]float64, 0, statisticCount())
	for _, calibratorName := range calibration.Names {
		metricValues := headlineValues(selectScored(statistics.scored[calibratorName], resampleIndices))
		valuesByCalibrator[calibratorName] = metricValues
		values = append(values, headlineOrder(metricValues)...)
	}

	for _, metric := range pairedMetrics {
		values = append(values, pairedDifferences(valuesByCalibrator, metric)...)
	}

	return values
}

func headlineValues(resampled []model.ScoredObservation) map[string]float64 {
	return map[string]float64{
		accuracy:        metrics.Accuracy(resampled),
		widthECE:        metrics.ECE(metrics.EqualWidth(resampled, metrics.ReferenceBinCount)),
		massECE:         metrics.ECE(metrics.EqualMass(resampled, metrics.ReferenceBinCount)),
		brier:           metrics.Brier(resampled),
		multiclassBrier: metrics.MulticlassBrier(resampled),
	}
}

func headlineOrder(metricValues map[string]float64) []float64 {
	ordered := make([]float64, len(headlineMetrics))
	for i, metric := range headlineMetrics {
		ordered[i] = metricValues[metric]
	}

	return ordered
}

func pairedDifferences(valuesByCalibrator map[string]map[string]float64, metric string) []float64 {
	differences := make([]float64, len(calibratorPairs))
	for i, pair := range calibratorPairs {
		differences[i] = valuesByCalibrator[pair[0]][metric] - valuesByCalibrator[pair[1]][metric]
	}

	return differences
}

func selectScored(scored []model.ScoredObservation, indices []int) []model.ScoredObservation {
	selected := make([]model.ScoredObservation, len(indices))
	for i, j := range indices {
		selected[i] = scored[j]
	}

	return selected
}
