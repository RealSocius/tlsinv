package resolve

import (
	"math"
	"math/rand/v2"
	"sort"
)

// Scored is one test observation under one model and calibrator: the
// confidence q of the top-1 class and whether that class is right, plus what
// the multiclass Brier score needs.
type Scored struct {
	Host     string
	True     string
	Pred     string
	Q        float64
	Correct  bool
	ProbTrue float64
	SumSq    float64
}

// score rescales the model's distribution so the top-1 class carries the
// calibrated q and the other classes share 1-q in their original
// proportions; only the top-1 confidence is calibrated.
func score(o Obs, p Prediction, cal Calibrator) Scored {
	class, conf, z := p.Top()
	q := cal.Map(z)
	others := len(p.Classes) - 1
	scale := 0.0
	if conf < 1 {
		scale = (1 - q) / (1 - conf)
	}
	s := Scored{Host: o.Host, True: o.Label, Pred: class, Q: q, Correct: class == o.Label, SumSq: q * q}
	for i, c := range p.Classes {
		if c == class {
			continue
		}
		pc := math.Exp(p.LogP[i]) * scale
		if conf >= 1 && others > 0 {
			pc = (1 - q) / float64(others)
		}
		s.SumSq += pc * pc
		if c == o.Label {
			s.ProbTrue = pc
		}
	}
	if s.Correct {
		s.ProbTrue = q
	}
	return s
}

// Bin is one bin of a reliability diagram.
type Bin struct {
	Lower, Upper float64
	N            int
	Conf, Acc    float64
}

// EqualWidth bins confidences into m bins of equal width on [0, 1].
func EqualWidth(s []Scored, m int) []Bin {
	bins := make([]Bin, m)
	for i := range bins {
		bins[i].Lower, bins[i].Upper = float64(i)/float64(m), float64(i+1)/float64(m)
	}
	for _, x := range s {
		i := int(x.Q * float64(m))
		if i == m {
			i--
		}
		add(&bins[i], x)
	}
	return finish(bins)
}

// EqualMass bins confidences into m bins of (nearly) equal count; equal
// confidences stay in one bin.
func EqualMass(s []Scored, m int) []Bin {
	sorted := append([]Scored(nil), s...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Q < sorted[j].Q })
	var bins []Bin
	for i := 0; i < len(sorted); {
		end := min(len(sorted), i+int(math.Ceil(float64(len(sorted))/float64(m))))
		for end < len(sorted) && sorted[end].Q == sorted[end-1].Q {
			end++
		}
		b := Bin{Lower: sorted[i].Q, Upper: sorted[end-1].Q}
		for _, x := range sorted[i:end] {
			add(&b, x)
		}
		bins = append(bins, b)
		i = end
	}
	return finish(bins)
}

func add(b *Bin, x Scored) {
	b.N++
	b.Conf += x.Q
	if x.Correct {
		b.Acc++
	}
}

func finish(bins []Bin) []Bin {
	for i := range bins {
		if bins[i].N > 0 {
			bins[i].Conf /= float64(bins[i].N)
			bins[i].Acc /= float64(bins[i].N)
		}
	}
	return bins
}

// ECE is Σ |B_m|/n · |acc(B_m) − conf(B_m)| (Guo et al. 2017).
func ECE(bins []Bin) float64 {
	n, sum := 0, 0.0
	for _, b := range bins {
		n += b.N
		sum += float64(b.N) * math.Abs(b.Acc-b.Conf)
	}
	return sum / float64(n)
}

// Brier is the mean squared error of the top-1 confidence against whether
// the top-1 class is right.
func Brier(s []Scored) float64 {
	sum := 0.0
	for _, x := range s {
		o := 0.0
		if x.Correct {
			o = 1
		}
		sum += (x.Q - o) * (x.Q - o)
	}
	return sum / float64(len(s))
}

// Murphy decomposes the Brier score over the given bins into reliability,
// resolution and uncertainty. With confidences binned, the three do not sum
// exactly to the Brier score; Within is the remainder, the spread of
// confidences inside the bins.
type Murphy struct {
	Reliability, Resolution, Uncertainty, Within float64
}

func Decompose(s []Scored, bins []Bin) Murphy {
	n := float64(len(s))
	acc := Accuracy(s)
	var m Murphy
	for _, b := range bins {
		w := float64(b.N) / n
		m.Reliability += w * (b.Conf - b.Acc) * (b.Conf - b.Acc)
		m.Resolution += w * (b.Acc - acc) * (b.Acc - acc)
	}
	m.Uncertainty = acc * (1 - acc)
	m.Within = Brier(s) - (m.Reliability - m.Resolution + m.Uncertainty)
	return m
}

// MulticlassBrier is Brier's (1950) score over all classes,
// Σ_k (p_k − y_k)², averaged over observations.
func MulticlassBrier(s []Scored) float64 {
	sum := 0.0
	for _, x := range s {
		sum += x.SumSq - 2*x.ProbTrue + 1
	}
	return sum / float64(len(s))
}

func Accuracy(s []Scored) float64 {
	n := 0
	for _, x := range s {
		if x.Correct {
			n++
		}
	}
	return float64(n) / float64(len(s))
}

// MacroPR averages precision and recall over the true classes of the test
// part, so a class is weighted by its existence, not by how often it
// connects. A class never predicted has precision 0.
func MacroPR(s []Scored) (precision, recall float64) {
	tp, predicted, actual := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for _, x := range s {
		predicted[x.Pred]++
		actual[x.True]++
		if x.Correct {
			tp[x.True]++
		}
	}
	for _, c := range sortedKeys(actual) {
		n := actual[c]
		recall += tp[c] / n
		if predicted[c] > 0 {
			precision += tp[c] / predicted[c]
		}
	}
	k := float64(len(actual))
	return precision / k, recall / k
}

// CoveragePoint is the share of observations kept at confidence ≥ τ and the
// accuracy among them.
type CoveragePoint struct {
	Tau, Coverage, Accuracy float64
	Kept                    int
}

func AccuracyCoverage(s []Scored, taus []float64) []CoveragePoint {
	var out []CoveragePoint
	for _, t := range taus {
		p := CoveragePoint{Tau: t}
		right := 0
		for _, x := range s {
			if x.Q >= t {
				p.Kept++
				if x.Correct {
					right++
				}
			}
		}
		p.Coverage = float64(p.Kept) / float64(len(s))
		if p.Kept > 0 {
			p.Accuracy = float64(right) / float64(p.Kept)
		}
		out = append(out, p)
	}
	return out
}

// Interval is a bootstrap interval of one statistic.
type Interval struct {
	Estimate                   float64
	PercentileLo, PercentileHi float64
	BCaLo, BCaHi               float64
	Resamples                  int
}

// Bootstrap resamples whole units (observations, or all observations of a
// host) with replacement and reports a percentile and a BCa interval for
// each statistic; statistics computed on the same resample are paired. The
// seed is fixed, so a run is repeatable.
func Bootstrap(units [][]int, stat func(idx []int) []float64, resamples int, seed uint64, level float64) []Interval {
	all := flatten(units)
	est := stat(all)
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	boot := make([][]float64, len(est))
	for b := 0; b < resamples; b++ {
		var idx []int
		for range units {
			idx = append(idx, units[rng.IntN(len(units))]...)
		}
		for k, v := range stat(idx) {
			boot[k] = append(boot[k], v)
		}
	}
	jack := make([][]float64, len(est))
	for leave := range units {
		var idx []int
		for u, members := range units {
			if u != leave {
				idx = append(idx, members...)
			}
		}
		for k, v := range stat(idx) {
			jack[k] = append(jack[k], v)
		}
	}
	alpha := (1 - level) / 2
	out := make([]Interval, len(est))
	for k := range est {
		sort.Float64s(boot[k])
		out[k] = Interval{Estimate: est[k], Resamples: resamples,
			PercentileLo: quantile(boot[k], alpha), PercentileHi: quantile(boot[k], 1-alpha)}
		out[k].BCaLo, out[k].BCaHi = bca(est[k], boot[k], jack[k], alpha)
	}
	return out
}

// bca is Efron's bias-corrected and accelerated interval: the bias from the
// share of resamples below the estimate, the acceleration from the jackknife.
func bca(est float64, boot, jack []float64, alpha float64) (lo, hi float64) {
	below := 0
	for _, v := range boot {
		if v < est {
			below++
		}
	}
	share := float64(below) / float64(len(boot))
	if share == 0 || share == 1 {
		return math.NaN(), math.NaN()
	}
	z0 := normInv(share)
	mean := 0.0
	for _, v := range jack {
		mean += v
	}
	mean /= float64(len(jack))
	num, den := 0.0, 0.0
	for _, v := range jack {
		d := mean - v
		num += d * d * d
		den += d * d
	}
	a := 0.0
	if den > 0 {
		a = num / (6 * math.Pow(den, 1.5))
	}
	adjust := func(z float64) float64 {
		return normCDF(z0 + (z0+z)/(1-a*(z0+z)))
	}
	return quantile(boot, adjust(normInv(alpha))), quantile(boot, adjust(normInv(1-alpha)))
}

func quantile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 || math.IsNaN(p) {
		return math.NaN()
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(sorted)-1)
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}

func normInv(p float64) float64 { return math.Sqrt2 * math.Erfinv(2*p-1) }

func normCDF(z float64) float64 { return 0.5 * math.Erfc(-z/math.Sqrt2) }

func flatten(units [][]int) []int {
	var all []int
	for _, u := range units {
		all = append(all, u...)
	}
	return all
}
