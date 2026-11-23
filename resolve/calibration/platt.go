package calibration

import (
	"fmt"
	"math"
)

// Newton iterations of the Platt fit, their stopping thresholds and the
// ridge added to the Hessian's diagonal.
const (
	plattIterations             = 200
	plattMinimumStep            = 1e-12
	plattMinimumChange          = 1e-10
	plattMinimumRelativeDecline = 1e-12
	plattHessianRegularisation  = 1e-9
)

// PlattScaling is q = σ(A·z + B) on the log-odds z, fitted to Platt's (1999)
// smoothed targets so A and B stay finite on a separable calibration part.
type PlattScaling struct{ A, B float64 }

// fitPlatt minimises the log loss of σ(slope·z + intercept) against the
// smoothed targets by damped Newton steps, starting from the identity.
func fitPlatt(logOdds []float64, correct []bool) (PlattScaling, error) {
	target := plattTargets(correct)
	clamped := make([]float64, len(logOdds))
	for i := range logOdds {
		clamped[i] = ClampLogOdds(logOdds[i])
	}

	slope, intercept := 1.0, 0.0
	current := plattLoss(slope, intercept, clamped, target)
	for range plattIterations {
		stepSlope, stepIntercept := plattNewtonStep(slope, intercept, clamped, target)

		previous := current
		var step float64
		step, slope, intercept, current = plattLineSearch(slope, intercept, stepSlope, stepIntercept, current, clamped, target)
		if plattConverged(step, stepSlope, stepIntercept, previous, current) {
			return PlattScaling{A: slope, B: intercept}, nil
		}
	}

	return PlattScaling{}, fmt.Errorf("platt: no convergence in %d iterations", plattIterations)
}

// plattConverged stops when the line search found no step, the parameters
// barely moved, or the loss barely fell.
func plattConverged(step, stepSlope, stepIntercept, previous, current float64) bool {
	return step <= plattMinimumStep ||
		math.Abs(step*stepSlope) < plattMinimumChange && math.Abs(step*stepIntercept) < plattMinimumChange ||
		previous-current <= plattMinimumRelativeDecline*math.Abs(previous)
}

// plattLineSearch halves the step until the loss does not rise; a returned
// step at or below plattMinimumStep means none was found.
func plattLineSearch(
	slope, intercept, stepSlope, stepIntercept, current float64,
	clamped, target []float64,
) (step, newSlope, newIntercept, loss float64) {
	for step = 1.0; step > plattMinimumStep; step /= 2 {
		if candidateLoss := plattLoss(slope-step*stepSlope, intercept-step*stepIntercept, clamped, target); candidateLoss <= current {
			return step, slope - step*stepSlope, intercept - step*stepIntercept, candidateLoss
		}
	}

	return step, slope, intercept, current
}

// plattTargets are (N₊+1)/(N₊+2) for a right and 1/(N₋+2) for a wrong prediction.
func plattTargets(correct []bool) []float64 {
	positiveCount, negativeCount := 0.0, 0.0
	for _, isCorrect := range correct {
		if isCorrect {
			positiveCount++
		} else {
			negativeCount++
		}
	}

	positiveTarget, negativeTarget := (positiveCount+1)/(positiveCount+2), 1/(negativeCount+2)
	target := make([]float64, len(correct))
	for i := range correct {
		target[i] = negativeTarget
		if correct[i] {
			target[i] = positiveTarget
		}
	}

	return target
}

func plattLoss(slope, intercept float64, clamped, target []float64) float64 {
	loss := 0.0
	for i := range clamped {
		linear := slope*clamped[i] + intercept
		loss += softplus(linear) - target[i]*linear
	}

	return loss
}

// plattNewtonStep is the Newton direction of the Platt loss, the plain
// gradient when the slightly regularised Hessian is not positive definite.
func plattNewtonStep(slope, intercept float64, clamped, target []float64) (stepSlope, stepIntercept float64) {
	var gradientSlope, gradientIntercept, hessianSlopeSlope, hessianSlopeIntercept, hessianInterceptIntercept float64
	for i := range clamped {
		probability := sigmoid(slope*clamped[i] + intercept)
		residual, weight := probability-target[i], probability*(1-probability)
		gradientSlope += residual * clamped[i]
		gradientIntercept += residual
		hessianSlopeSlope += weight * clamped[i] * clamped[i]
		hessianSlopeIntercept += weight * clamped[i]
		hessianInterceptIntercept += weight
	}

	hessianSlopeSlope, hessianInterceptIntercept = hessianSlopeSlope+plattHessianRegularisation, hessianInterceptIntercept+plattHessianRegularisation
	determinant := hessianSlopeSlope*hessianInterceptIntercept - hessianSlopeIntercept*hessianSlopeIntercept
	stepSlope, stepIntercept = gradientSlope, gradientIntercept
	if determinant > 0 {
		stepSlope = (hessianInterceptIntercept*gradientSlope - hessianSlopeIntercept*gradientIntercept) / determinant
		stepIntercept = (hessianSlopeSlope*gradientIntercept - hessianSlopeIntercept*gradientSlope) / determinant
	}

	return stepSlope, stepIntercept
}

// softplus is ln(1 + e^x) without overflow.
func softplus(linear float64) float64 {
	if linear > 0 {
		return linear + math.Log1p(math.Exp(-linear))
	}

	return math.Log1p(math.Exp(linear))
}

func (scaling PlattScaling) Map(logOdds float64) float64 {
	return sigmoid(scaling.A*ClampLogOdds(logOdds) + scaling.B)
}
