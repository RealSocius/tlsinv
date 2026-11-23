package bootstrap

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
)

type Interval struct {
	Estimate                         float64
	PercentileLower, PercentileUpper float64
	BCaLower, BCaUpper               float64
	Resamples                        int
}

// resampleStatistics computes every statistic on the observations at resampleIndices.
type resampleStatistics func(resampleIndices []int) []float64

// bootstrap reports a percentile and a BCa interval for each statistic.
//
// Steps:
//   - estimates on all units;
//   - resamples whole units with replacement, from a fixed seed so a run repeats;
//   - leaves out one unit at a time for the jackknife BCa needs.
//
// Statistics computed on the same resample are paired.
func bootstrap(
	units [][]int,
	statistic resampleStatistics,
	resamples int,
	seed uint64,
	level float64,
) []Interval {
	estimates := statistic(slices.Concat(units...))
	generator := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))

	bootstrapValues := make([][]float64, len(estimates))
	for range resamples {
		appendColumns(bootstrapValues, statistic(drawResample(units, generator)))
	}

	jackknifeValues := make([][]float64, len(estimates))
	for left := range units {
		appendColumns(jackknifeValues, statistic(leaveOneOut(units, left)))
	}

	tailShare := (1 - level) / 2
	intervals := make([]Interval, len(estimates))
	for k := range estimates {
		sort.Float64s(bootstrapValues[k])
		intervals[k] = Interval{
			Estimate:        estimates[k],
			Resamples:       resamples,
			PercentileLower: quantile(bootstrapValues[k], tailShare),
			PercentileUpper: quantile(bootstrapValues[k], 1-tailShare),
		}
		intervals[k].BCaLower, intervals[k].BCaUpper = bcaBounds(estimates[k], bootstrapValues[k], jackknifeValues[k], tailShare)
	}

	return intervals
}

// drawResample draws as many units as there are, with replacement.
func drawResample(units [][]int, generator *rand.Rand) []int {
	var resampleIndices []int
	for range units {
		resampleIndices = append(resampleIndices, units[generator.IntN(len(units))]...)
	}

	return resampleIndices
}

// appendColumns appends each statistic of one resample to its own column.
func appendColumns(columns [][]float64, statistics []float64) {
	for k, value := range statistics {
		columns[k] = append(columns[k], value)
	}
}

func leaveOneOut(units [][]int, left int) []int {
	var resampleIndices []int
	for unit, members := range units {
		if unit != left {
			resampleIndices = append(resampleIndices, members...)
		}
	}

	return resampleIndices
}

func quantile(sorted []float64, probability float64) float64 {
	if len(sorted) == 0 || math.IsNaN(probability) {
		return math.NaN()
	}

	position := probability * float64(len(sorted)-1)
	lowerIndex := int(math.Floor(position))
	upperIndex := min(lowerIndex+1, len(sorted)-1)

	return sorted[lowerIndex] + (position-float64(lowerIndex))*(sorted[upperIndex]-sorted[lowerIndex])
}
