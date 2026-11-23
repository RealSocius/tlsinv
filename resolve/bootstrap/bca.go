package bootstrap

import "math"

// bcaBounds is Efron's bias-corrected and accelerated interval.
//
// Steps:
//   - biasCorrection (ẑ₀ in Efron's notation) from the share of resamples
//     below the estimate;
//   - acceleration (â) from the jackknife;
//   - both shift the quantile levels of the sorted bootstrap values.
//
// Returns NaN bounds when no resample or every resample is below the estimate.
func bcaBounds(estimate float64, bootstrapValues, jackknifeValues []float64, tailShare float64) (lower, upper float64) {
	belowShare := shareBelow(bootstrapValues, estimate)
	if belowShare == 0 || belowShare == 1 {
		return math.NaN(), math.NaN()
	}

	acceleration := jackknifeAcceleration(jackknifeValues)

	return quantile(bootstrapValues, bcaLevel(belowShare, acceleration, tailShare)),
		quantile(bootstrapValues, bcaLevel(belowShare, acceleration, 1-tailShare))
}

func shareBelow(values []float64, estimate float64) float64 {
	belowCount := 0
	for _, value := range values {
		if value < estimate {
			belowCount++
		}
	}

	return float64(belowCount) / float64(len(values))
}

// jackknifeAcceleration is Σd³ / (6 (Σd²)^1.5) over the deviations d of the
// jackknife values from their mean, 0 when they do not vary.
func jackknifeAcceleration(jackknifeValues []float64) float64 {
	mean := 0.0
	for _, value := range jackknifeValues {
		mean += value
	}
	mean /= float64(len(jackknifeValues))

	cubedSum, squaredSum := 0.0, 0.0
	for _, value := range jackknifeValues {
		deviation := mean - value
		cubedSum += deviation * deviation * deviation
		squaredSum += deviation * deviation
	}

	acceleration := 0.0
	if squaredSum > 0 {
		acceleration = cubedSum / (6 * math.Pow(squaredSum, 1.5))
	}

	return acceleration
}

// bcaLevel is the quantile level BCa uses in place of the tail probability.
// It computes biasCorrection itself so arm64 FMA fusion stays bit-identical.
func bcaLevel(belowShare, acceleration, tailProbability float64) float64 {
	biasCorrection := inverseNormalCDF(belowShare)
	normalQuantile := inverseNormalCDF(tailProbability)

	return normalCDF(biasCorrection + (biasCorrection+normalQuantile)/(1-acceleration*(biasCorrection+normalQuantile)))
}

func inverseNormalCDF(probability float64) float64 {
	return math.Sqrt2 * math.Erfinv(2*probability-1)
}

func normalCDF(standardScore float64) float64 {
	return 0.5 * math.Erfc(-standardScore/math.Sqrt2)
}
