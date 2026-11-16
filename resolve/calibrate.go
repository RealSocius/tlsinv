package resolve

import (
	"fmt"
	"math"
	"sort"
)

// A calibrator maps the top-1 log-odds to a confidence. It is fitted on the
// calibration part only.
type calibrator interface {
	Map(logOdds float64) float64
}

// uncalibrated is the model's own top-1 probability.
type uncalibrated struct{}

func (uncalibrated) Map(z float64) float64 { return sigmoid(z) }

// plattScaling is q = σ(a·z + b) on the log-odds z. The targets are plattScaling's (1999)
// smoothed labels (N₊+1)/(N₊+2) and 1/(N₋+2), which keep a and b finite when
// the calibration part is separable, as it is wherever every prediction of
// one confidence is right.
type plattScaling struct{ A, B float64 }

func fitPlatt(z []float64, correct []bool) (plattScaling, error) {
	pos, neg := 0.0, 0.0
	for _, c := range correct {
		if c {
			pos++
		} else {
			neg++
		}
	}
	hi, lo := (pos+1)/(pos+2), 1/(neg+2)
	target := make([]float64, len(z))
	zc := make([]float64, len(z))
	for i := range z {
		target[i], zc[i] = lo, clampLogOdds(z[i])
		if correct[i] {
			target[i] = hi
		}
	}
	loss := func(a, b float64) float64 {
		l := 0.0
		for i := range zc {
			x := a*zc[i] + b
			l += softplus(x) - target[i]*x
		}
		return l
	}
	a, b := 1.0, 0.0
	current := loss(a, b)
	for iter := 0; iter < 200; iter++ {
		var ga, gb, haa, hab, hbb float64
		for i := range zc {
			q := sigmoid(a*zc[i] + b)
			d, w := q-target[i], q*(1-q)
			ga += d * zc[i]
			gb += d
			haa += w * zc[i] * zc[i]
			hab += w * zc[i]
			hbb += w
		}
		haa, hbb = haa+1e-9, hbb+1e-9
		det := haa*hbb - hab*hab
		da, db := ga, gb
		if det > 0 {
			da, db = (hbb*ga-hab*gb)/det, (haa*gb-hab*ga)/det
		}
		step, previous := 1.0, current
		for ; step > 1e-12; step /= 2 {
			if l := loss(a-step*da, b-step*db); l <= current {
				a, b, current = a-step*da, b-step*db, l
				break
			}
		}
		if step <= 1e-12 || math.Abs(step*da) < 1e-10 && math.Abs(step*db) < 1e-10 || previous-current <= 1e-12*math.Abs(previous) {
			return plattScaling{A: a, B: b}, nil
		}
	}
	return plattScaling{}, fmt.Errorf("platt: no convergence in 200 iterations")
}

// softplus is ln(1 + e^x) without overflow.
func softplus(x float64) float64 {
	if x > 0 {
		return x + math.Log1p(math.Exp(-x))
	}
	return math.Log1p(math.Exp(x))
}

func (p plattScaling) Map(z float64) float64 { return sigmoid(p.A*clampLogOdds(z) + p.B) }

// isotonic is the monotone step function fitted by pool adjacent violators.
// Equal log-odds are pooled first, so one input never maps to two outputs.
type isotonic struct {
	Upper []float64
	Value []float64
}

func fitIsotonic(z []float64, correct []bool) isotonic {
	idx := make([]int, len(z))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return z[idx[i]] < z[idx[j]] })
	clamped := make([]float64, len(z))
	for i, v := range z {
		clamped[i] = clampLogOdds(v)
	}
	z = clamped
	type block struct{ upper, sum, n float64 }
	var blocks []block
	for _, i := range idx {
		y := 0.0
		if correct[i] {
			y = 1
		}
		if len(blocks) > 0 && blocks[len(blocks)-1].upper == z[i] {
			blocks[len(blocks)-1].sum += y
			blocks[len(blocks)-1].n++
			continue
		}
		blocks = append(blocks, block{z[i], y, 1})
	}
	var pooled []block
	for _, b := range blocks {
		pooled = append(pooled, b)
		for len(pooled) > 1 {
			last, prev := pooled[len(pooled)-1], pooled[len(pooled)-2]
			if prev.sum/prev.n <= last.sum/last.n {
				break
			}
			pooled = append(pooled[:len(pooled)-2], block{last.upper, prev.sum + last.sum, prev.n + last.n})
		}
	}
	iso := isotonic{}
	for _, b := range pooled {
		iso.Upper = append(iso.Upper, b.upper)
		iso.Value = append(iso.Value, b.sum/b.n)
	}
	return iso
}

// Map takes the value of the first block whose upper end reaches z, and the
// last block's value beyond the fitted range.
func (s isotonic) Map(z float64) float64 {
	i := sort.SearchFloat64s(s.Upper, clampLogOdds(z))
	if i == len(s.Upper) {
		i--
	}
	return s.Value[i]
}

func sigmoid(x float64) float64 {
	if x >= 0 {
		return 1 / (1 + math.Exp(-x))
	}
	e := math.Exp(x)
	return e / (1 + e)
}

// clampLogOdds replaces an infinite log-odds, which only a single possible
// class or a count of zero produces, by a finite bound far beyond any value
// a smoothed model reaches.
func clampLogOdds(z float64) float64 {
	const bound = 1000
	return math.Max(-bound, math.Min(bound, z))
}
