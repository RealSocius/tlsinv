package resolve

import (
	"math"
	"math/rand/v2"
	"sort"
)

// scoredObservation is one test observation under one model and calibrator: the
// confidence q of the top-1 class and whether that class is right, plus what
// the multiclass Brier score needs.
type scoredObservation struct {
	host     string
	label    string
	pred     string
	q        float64
	correct  bool
	probTrue float64
	sumSq    float64
}

// score rescales the model's distribution so the top-1 class carries the
// calibrated q and the other classes share 1-q in their original
// proportions; only the top-1 confidence is calibrated.
func score(o observation, p prediction, cal calibrator) scoredObservation {
	class, conf, z := p.top()
	q := cal.Map(z)
	others := len(p.classes) - 1
	scale := 0.0
	if conf < 1 {
		scale = (1 - q) / (1 - conf)
	}
	s := scoredObservation{host: o.Host, label: o.Label, pred: class, q: q, correct: class == o.Label, sumSq: q * q}
	for i, c := range p.classes {
		if c == class {
			continue
		}
		pc := math.Exp(p.logP[i]) * scale
		if conf >= 1 && others > 0 {
			pc = (1 - q) / float64(others)
		}
		s.sumSq += pc * pc
		if c == o.Label {
			s.probTrue = pc
		}
	}
	if s.correct {
		s.probTrue = q
	}
	return s
}

// bin is one bin of a reliability diagram.
type bin struct {
	lower, upper float64
	n            int
	conf, acc    float64
}

// equalWidth bins confidences into m bins of equal width on [0, 1].
func equalWidth(s []scoredObservation, m int) []bin {
	bins := make([]bin, m)
	for i := range bins {
		bins[i].lower, bins[i].upper = float64(i)/float64(m), float64(i+1)/float64(m)
	}
	for _, x := range s {
		i := int(x.q * float64(m))
		if i == m {
			i--
		}
		add(&bins[i], x)
	}
	return finish(bins)
}

// equalMass bins confidences into m bins of (nearly) equal count; equal
// confidences stay in one bin.
func equalMass(s []scoredObservation, m int) []bin {
	sorted := append([]scoredObservation(nil), s...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].q < sorted[j].q })
	var bins []bin
	for i := 0; i < len(sorted); {
		end := min(len(sorted), i+int(math.Ceil(float64(len(sorted))/float64(m))))
		for end < len(sorted) && sorted[end].q == sorted[end-1].q {
			end++
		}
		b := bin{lower: sorted[i].q, upper: sorted[end-1].q}
		for _, x := range sorted[i:end] {
			add(&b, x)
		}
		bins = append(bins, b)
		i = end
	}
	return finish(bins)
}

func add(b *bin, x scoredObservation) {
	b.n++
	b.conf += x.q
	if x.correct {
		b.acc++
	}
}

func finish(bins []bin) []bin {
	for i := range bins {
		if bins[i].n > 0 {
			bins[i].conf /= float64(bins[i].n)
			bins[i].acc /= float64(bins[i].n)
		}
	}
	return bins
}

// ece is Σ |B_m|/n · |acc(B_m) − conf(B_m)| (Guo et al. 2017).
func ece(bins []bin) float64 {
	n, sum := 0, 0.0
	for _, b := range bins {
		n += b.n
		sum += float64(b.n) * math.Abs(b.acc-b.conf)
	}
	return sum / float64(n)
}

// brier is the mean squared error of the top-1 confidence against whether
// the top-1 class is right.
func brier(s []scoredObservation) float64 {
	sum := 0.0
	for _, x := range s {
		o := 0.0
		if x.correct {
			o = 1
		}
		sum += (x.q - o) * (x.q - o)
	}
	return sum / float64(len(s))
}

// murphy decomposes the Brier score over the given bins into reliability,
// resolution and uncertainty. With confidences binned, the three do not sum
// exactly to the Brier score; within is the remainder, the spread of
// confidences inside the bins.
type murphy struct {
	reliability, resolution, uncertainty, within float64
}

func decompose(s []scoredObservation, bins []bin) murphy {
	n := float64(len(s))
	acc := accuracy(s)
	var m murphy
	for _, b := range bins {
		w := float64(b.n) / n
		m.reliability += w * (b.conf - b.acc) * (b.conf - b.acc)
		m.resolution += w * (b.acc - acc) * (b.acc - acc)
	}
	m.uncertainty = acc * (1 - acc)
	m.within = brier(s) - (m.reliability - m.resolution + m.uncertainty)
	return m
}

// multiclassBrier is Brier's (1950) score over all classes,
// Σ_k (p_k − y_k)², averaged over observations.
func multiclassBrier(s []scoredObservation) float64 {
	sum := 0.0
	for _, x := range s {
		sum += x.sumSq - 2*x.probTrue + 1
	}
	return sum / float64(len(s))
}

func accuracy(s []scoredObservation) float64 {
	n := 0
	for _, x := range s {
		if x.correct {
			n++
		}
	}
	return float64(n) / float64(len(s))
}

// macroPR averages precision and recall over the true classes of the test
// part, so a class is weighted by its existence, not by how often it
// connects. A class never predicted has precision 0.
func macroPR(s []scoredObservation) (precision, recall float64) {
	tp, predicted, actual := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for _, x := range s {
		predicted[x.pred]++
		actual[x.label]++
		if x.correct {
			tp[x.label]++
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

// coveragePoint is the share of observations kept at confidence ≥ τ and the
// accuracy among them.
type coveragePoint struct {
	tau, coverage, accuracy float64
	kept                    int
}

func accuracyCoverage(s []scoredObservation, taus []float64) []coveragePoint {
	var out []coveragePoint
	for _, t := range taus {
		p := coveragePoint{tau: t}
		right := 0
		for _, x := range s {
			if x.q >= t {
				p.kept++
				if x.correct {
					right++
				}
			}
		}
		p.coverage = float64(p.kept) / float64(len(s))
		if p.kept > 0 {
			p.accuracy = float64(right) / float64(p.kept)
		}
		out = append(out, p)
	}
	return out
}

// interval is a bootstrap interval of one statistic.
type interval struct {
	estimate                   float64
	percentileLo, percentileHi float64
	bcaLo, bcaHi               float64
	resamples                  int
}

// bootstrap resamples whole units (observations, or all observations of a
// host) with replacement and reports a percentile and a BCa interval for
// each statistic; statistics computed on the same resample are paired. The
// seed is fixed, so a run is repeatable.
func bootstrap(units [][]int, stat func(idx []int) []float64, resamples int, seed uint64, level float64) []interval {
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
	out := make([]interval, len(est))
	for k := range est {
		sort.Float64s(boot[k])
		out[k] = interval{estimate: est[k], resamples: resamples,
			percentileLo: quantile(boot[k], alpha), percentileHi: quantile(boot[k], 1-alpha)}
		out[k].bcaLo, out[k].bcaHi = bca(est[k], boot[k], jack[k], alpha)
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
