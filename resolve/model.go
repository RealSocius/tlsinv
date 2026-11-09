package resolve

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Prediction is a model's answer for one observation: a log posterior per
// class, normalised, so the top-1 log-odds can be taken without passing
// through a probability that has already rounded to 1.
type Prediction struct {
	Classes []string
	LogP    []float64
}

// Top is the most probable class, its probability and its log-odds
// ln(p/(1-p)), computed from the log posteriors.
func (p Prediction) Top() (class string, conf, logOdds float64) {
	best := 0
	for i := range p.LogP {
		if p.LogP[i] > p.LogP[best] || p.LogP[i] == p.LogP[best] && p.Classes[i] < p.Classes[best] {
			best = i
		}
	}
	rest := math.Inf(-1)
	for i, lp := range p.LogP {
		if i != best {
			rest = logAdd(rest, lp)
		}
	}
	return p.Classes[best], math.Exp(p.LogP[best]), p.LogP[best] - rest
}

// Prob is the probability of class c, 0 for a class the model does not know.
func (p Prediction) Prob(c string) float64 {
	for i, k := range p.Classes {
		if k == c {
			return math.Exp(p.LogP[i])
		}
	}
	return 0
}

type Model interface {
	Predict(o Obs) Prediction
}

// NaiveBayes is the weighted model P(c|x) ∝ Π_f P(x_f|c)^w_f with a uniform
// prior and Lidstone smoothing.
type NaiveBayes struct {
	Feats   []int
	Classes []string
	Alpha   float64
	Weights []float64
	counts  []map[string]map[string]float64
	perC    map[string]float64
	values  []int
}

// FitNaiveBayes estimates the conditional probabilities on obs. Each
// feature's values include one for "not seen in fitting", so a smoothed
// probability is left for it and the distribution still sums to one.
func FitNaiveBayes(obs []Obs, feats []int, alpha float64, weighted bool) *NaiveBayes {
	m := &NaiveBayes{Feats: feats, Alpha: alpha, perC: map[string]float64{}}
	for range feats {
		m.counts = append(m.counts, map[string]map[string]float64{})
	}
	for _, o := range obs {
		m.perC[o.Label]++
		for i, f := range feats {
			if m.counts[i][o.F[f]] == nil {
				m.counts[i][o.F[f]] = map[string]float64{}
			}
			m.counts[i][o.F[f]][o.Label]++
		}
	}
	for c := range m.perC {
		m.Classes = append(m.Classes, c)
	}
	sort.Strings(m.Classes)
	for i := range feats {
		m.values = append(m.values, len(m.counts[i])+1)
		w := 1.0
		if weighted {
			w = gainRatio(obs, feats[i])
		}
		m.Weights = append(m.Weights, w)
	}
	return m
}

func (m *NaiveBayes) Predict(o Obs) Prediction {
	logp := make([]float64, len(m.Classes))
	for k, c := range m.Classes {
		for i, f := range m.Feats {
			n := m.counts[i][o.F[f]][c]
			logp[k] += m.Weights[i] * math.Log((n+m.Alpha)/(m.perC[c]+m.Alpha*float64(m.values[i])))
		}
	}
	return normalise(m.Classes, logp)
}

// gainRatio is the information gain of the feature about the label, divided
// by the feature's own entropy, as in Anderson & McGrew (2020) after Zhang &
// Sheng (2004). A feature with a single value carries nothing and weighs 0.
func gainRatio(obs []Obs, f int) float64 {
	byValue := map[string]map[string]float64{}
	label := map[string]float64{}
	for _, o := range obs {
		if byValue[o.F[f]] == nil {
			byValue[o.F[f]] = map[string]float64{}
		}
		byValue[o.F[f]][o.Label]++
		label[o.Label]++
	}
	n := float64(len(obs))
	conditional, split := 0.0, 0.0
	for _, v := range sortedKeys(byValue) {
		classes := byValue[v]
		nv := 0.0
		for _, k := range sortedKeys(classes) {
			nv += classes[k]
		}
		conditional += nv / n * entropy(classes, nv)
		split -= nv / n * math.Log2(nv/n)
	}
	if split == 0 {
		return 0
	}
	return (entropy(label, n) - conditional) / split
}

func entropy(counts map[string]float64, n float64) float64 {
	h := 0.0
	for _, k := range sortedKeys(counts) {
		if c := counts[k]; c > 0 {
			h -= c / n * math.Log2(c/n)
		}
	}
	return h
}

// AlphaGrid are the smoothing values tried on the fit part.
var AlphaGrid = []float64{1e-6, 1e-5, 1e-4, 0.001, 0.01, 0.1, 0.5, 1, 2}

// SelectAlpha fits on the earlier half of the fit part and scores the mean
// log probability of the true class on the later half, so alpha is chosen
// without touching the calibration or test part. An observation whose class
// the earlier half lacks has no probability to score and is counted apart.
func SelectAlpha(fit []Obs, feats []int, weighted bool) (best float64, scores map[float64]float64, unscored int, err error) {
	sorted := append([]Obs(nil), fit...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].T < sorted[j].T })
	early, late := sorted[:len(sorted)/2], sorted[len(sorted)/2:]
	if len(early) == 0 || len(late) == 0 {
		return 0, nil, 0, fmt.Errorf("the fit part has %d observations, too few to choose alpha", len(fit))
	}
	scores = map[float64]float64{}
	bestScore := math.Inf(-1)
	for _, a := range AlphaGrid {
		m := FitNaiveBayes(early, feats, a, weighted)
		sum, n := 0.0, 0
		unscored = 0
		for _, o := range late {
			p := m.Predict(o)
			lp, ok := logProbOf(p, o.Label)
			if !ok {
				unscored++
				continue
			}
			sum += lp
			n++
		}
		if n == 0 {
			return 0, nil, unscored, fmt.Errorf("no observation of the later fit half has a class seen in the earlier half")
		}
		scores[a] = sum / float64(n)
		if scores[a] > bestScore {
			best, bestScore = a, scores[a]
		}
	}
	return best, scores, unscored, nil
}

// sortedKeys gives a fixed summation order, so results do not depend on map
// iteration and repeat to the last bit.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func logProbOf(p Prediction, c string) (float64, bool) {
	for i, k := range p.Classes {
		if k == c {
			return p.LogP[i], true
		}
	}
	return 0, false
}

// Majority predicts, for each complete combination of feature values, the
// class seen most often with it in fitting, with that share as confidence.
// An unseen combination gets the uniform distribution.
type Majority struct {
	Feats   []int
	Classes []string
	byKey   map[string]map[string]float64
}

func FitMajority(obs []Obs, feats []int) *Majority {
	m := &Majority{Feats: feats, byKey: map[string]map[string]float64{}}
	classes := map[string]bool{}
	for _, o := range obs {
		k := key(o, feats)
		if m.byKey[k] == nil {
			m.byKey[k] = map[string]float64{}
		}
		m.byKey[k][o.Label]++
		classes[o.Label] = true
	}
	for c := range classes {
		m.Classes = append(m.Classes, c)
	}
	sort.Strings(m.Classes)
	return m
}

func (m *Majority) Predict(o Obs) Prediction {
	logp := make([]float64, len(m.Classes))
	counts := m.byKey[key(o, m.Feats)]
	total := 0.0
	for _, n := range counts {
		total += n
	}
	for i, c := range m.Classes {
		if total == 0 {
			logp[i] = -math.Log(float64(len(m.Classes)))
		} else {
			logp[i] = math.Log(counts[c] / total)
		}
	}
	return Prediction{Classes: m.Classes, LogP: logp}
}

func key(o Obs, feats []int) string {
	parts := make([]string, len(feats))
	for i, f := range feats {
		parts[i] = o.F[f]
	}
	return strings.Join(parts, "\x00")
}

func normalise(classes []string, logp []float64) Prediction {
	z := math.Inf(-1)
	for _, lp := range logp {
		z = logAdd(z, lp)
	}
	out := make([]float64, len(logp))
	for i, lp := range logp {
		out[i] = lp - z
	}
	return Prediction{Classes: classes, LogP: out}
}

func logAdd(a, b float64) float64 {
	if math.IsInf(a, -1) {
		return b
	}
	if math.IsInf(b, -1) {
		return a
	}
	if a < b {
		a, b = b, a
	}
	return a + math.Log1p(math.Exp(b-a))
}
