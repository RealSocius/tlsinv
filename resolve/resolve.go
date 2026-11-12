package resolve

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// Options are everything an evaluation depends on besides the run itself;
// all of it is written next to the results.
type Options struct {
	Split     Split
	StacksCSV string
	Level     string
	Window    time.Duration
	Resamples int
	Unit      string
	Seed      uint64
	// Alpha fixes the smoothing in advance; 0 chooses it on the fit part.
	Alpha float64
	// Holdout classes are kept out of fitting and calibration and stay in the
	// test part, where every prediction of them is wrong by construction
	// (E4: how confident is the model about what it does not know).
	Holdout []string
}

var models = []string{"nb", "nb-w1", "majority", "boost"}

var calibrators = []string{"none", "platt", "isotonic"}

// eceBins are the bin counts ECE is reported for; 15 is the reference value
// of Guo et al. (2017), the others show how much the value depends on it.
var eceBins = []int{5, 10, 15, 20, 30}

// Evaluate fits every model in every regime on the fit part, fits both
// calibrators on the calibration part, and measures on the test part only.
func Evaluate(r run.Run, opts Options, progress io.Writer) (string, error) {
	if opts.Unit != "observation" && opts.Unit != "host" {
		return "", fmt.Errorf("bootstrap unit %q: use observation or host", opts.Unit)
	}
	all, err := Load(r.Dir, opts.StacksCSV, opts.Level)
	if err != nil {
		return "", err
	}
	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}
	name := opts.Split.Name + "-" + opts.Level
	for _, h := range opts.Holdout {
		name += "-without-" + h
	}
	if opts.Alpha > 0 {
		name += "-alpha-" + strconv.FormatFloat(opts.Alpha, 'g', -1, 64)
	}
	if opts.Unit != "observation" {
		name += "-by-" + opts.Unit
	}
	out := r.Path("derived", "resolve", name)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	config := map[string]any{"run": r.ID(), "tlsinv": code, "split": opts.Split, "stacks": opts.StacksCSV,
		"level": opts.Level, "window": opts.Window.String(), "resamples": opts.Resamples, "unit": opts.Unit,
		"seed": opts.Seed, "alpha_fixed": opts.Alpha, "holdout": opts.Holdout, "handshakes": len(all)}
	// Deduplicated once on the finest regime's features, so every regime
	// predicts the same observations and the regimes can be compared.
	fit, cal, test, err := opts.Split.Apply(Dedup(all, Regimes[len(Regimes)-1].Feats, opts.Window))
	if err != nil {
		return "", err
	}
	if fit, cal, err = withoutClasses(fit, cal, opts.Holdout); err != nil {
		return "", err
	}
	config["parts"] = map[string]any{"fit": len(fit), "calibrate": len(cal), "test": len(test), "classes": classCounts(fit, cal, test)}
	fmt.Fprintf(progress, "%d fit, %d calibrate, %d test observations\n", len(fit), len(cal), len(test))
	var res results
	for _, reg := range Regimes {
		for _, name := range models {
			if err := res.add(reg, name, fit, cal, test, opts); err != nil {
				return "", err
			}
		}
	}
	config["fitted"] = res.fitted
	if err := writeJSON(filepath.Join(out, "config.json"), config); err != nil {
		return "", err
	}
	if err := writeJSON(filepath.Join(out, "model.json"), SavedModel{Run: r.ID(), Code: code, Level: opts.Level,
		Window: opts.Window.String(), Alpha: opts.Alpha, Fit: fit, Calibrate: cal}); err != nil {
		return "", err
	}
	return out, res.write(out)
}

// results collect the rows of one evaluation, one regime and model at a time.
type results struct {
	predictions, calibration, metrics, reliability, coverage, fitted []map[string]any
}

// add fits a model of one regime on fit, both calibrators on cal, and
// measures on test.
func (res *results) add(reg Regime, name string, fit, cal, test []Obs, opts Options) error {
	seen := map[string]bool{}
	for _, o := range fit {
		seen[o.F[featJA4]] = true
	}
	calPred, testPred, about, err := fitAndPredict(name, fit, cal, test, reg.Feats, opts.Alpha)
	if err != nil {
		return fmt.Errorf("%s %s: %w", reg.Name, name, err)
	}
	about["model"], about["regime"] = name, reg.Name
	z := make([]float64, len(cal))
	right := make([]bool, len(cal))
	for i, p := range calPred {
		class, conf, lo := p.Top()
		z[i], right[i] = lo, class == cal[i].Label
		res.calibration = append(res.calibration, map[string]any{"model": name, "regime": reg.Name, "host": cal[i].Host,
			"t": cal[i].T, "true": cal[i].Label, "pred": class, "p": conf, "log_odds": clampLogOdds(lo), "correct": right[i]})
	}
	platt, err := FitPlatt(z, right)
	if err != nil {
		return fmt.Errorf("%s %s: %w", reg.Name, name, err)
	}
	iso := FitIsotonic(z, right)
	about["platt"], about["isotonic"] = platt, iso
	res.fitted = append(res.fitted, about)
	scored := map[string][]Scored{}
	for _, c := range calibrators {
		m := map[string]Calibrator{"none": Uncalibrated{}, "platt": platt, "isotonic": iso}[c]
		for i, p := range testPred {
			scored[c] = append(scored[c], score(test[i], p, m))
		}
	}
	tag := map[string]any{"model": name, "regime": reg.Name}
	for _, c := range calibrators {
		for i, s := range scored[c] {
			_, _, lo := testPred[i].Top()
			res.predictions = append(res.predictions, with(tag, "calibrator", c, "host", s.Host, "t", test[i].T,
				"true", s.True, "pred", s.Pred, "q", s.Q, "log_odds", clampLogOdds(lo), "correct", s.Correct,
				"ja4_seen", seen[test[i].F[featJA4]]))
		}
		for _, b := range EqualWidth(scored[c], 15) {
			res.reliability = append(res.reliability, with(tag, "calibrator", c, "binning", "width-15", "lower", b.Lower, "upper", b.Upper, "n", b.N, "conf", b.Conf, "acc", b.Acc))
		}
		for _, b := range EqualMass(scored[c], 15) {
			res.reliability = append(res.reliability, with(tag, "calibrator", c, "binning", "mass-15", "lower", b.Lower, "upper", b.Upper, "n", b.N, "conf", b.Conf, "acc", b.Acc))
		}
		for _, p := range AccuracyCoverage(scored[c], taus()) {
			res.coverage = append(res.coverage, with(tag, "calibrator", c, "tau", p.Tau, "coverage", p.Coverage, "accuracy", p.Accuracy, "kept", p.Kept))
		}
		for k, v := range pointMetrics(scored[c]) {
			res.metrics = append(res.metrics, with(tag, "calibrator", c, "metric", k, "estimate", v))
		}
	}
	names, intervals := bootstrapped(scored, units(test, opts.Unit), opts)
	for i, iv := range intervals {
		calibrator, metric, _ := strings.Cut(names[i], "|")
		res.metrics = append(res.metrics, with(tag, "calibrator", calibrator, "metric", metric, "estimate", iv.Estimate,
			"percentile_lo", iv.PercentileLo, "percentile_hi", iv.PercentileHi, "bca_lo", nanToNil(iv.BCaLo), "bca_hi", nanToNil(iv.BCaHi),
			"resamples", iv.Resamples, "unit", opts.Unit))
	}
	return nil
}

func (res *results) write(out string) error {
	for name, rows := range map[string][]map[string]any{"predictions": res.predictions, "calibration": res.calibration,
		"metrics": res.metrics, "reliability": res.reliability, "coverage": res.coverage} {
		if err := writeParquet(out, name, rows); err != nil {
			return err
		}
	}
	return nil
}

func fitAndPredict(name string, fit, cal, test []Obs, feats []int, fixedAlpha float64) (calPred, testPred []Prediction, about map[string]any, err error) {
	about = map[string]any{}
	var m Model
	switch name {
	case "nb", "nb-w1":
		weighted := name == "nb"
		alpha, scores, unscored := fixedAlpha, map[float64]float64{}, 0
		if fixedAlpha == 0 {
			if alpha, scores, unscored, err = SelectAlpha(fit, feats, weighted); err != nil {
				return nil, nil, nil, err
			}
		}
		nb := FitNaiveBayes(fit, feats, alpha, weighted)
		weights := map[string]float64{}
		for i, f := range feats {
			weights[featureNames[f]] = nb.Weights[i]
		}
		alphaScores := map[string]float64{}
		for a, s := range scores {
			alphaScores[fmt.Sprint(a)] = s
		}
		about["alpha"], about["alpha_scores"], about["alpha_unscored"], about["weights"] = alpha, alphaScores, unscored, weights
		about["alpha_at_grid_edge"] = fixedAlpha == 0 && (alpha == AlphaGrid[0] || alpha == AlphaGrid[len(AlphaGrid)-1])
		m = nb
	case "majority":
		m = FitMajority(fit, feats)
	case "boost":
		preds, versions, err := Boost(fit, append(append([]Obs(nil), cal...), test...), feats)
		if err != nil {
			return nil, nil, nil, err
		}
		about["versions"] = versions
		return preds[:len(cal)], preds[len(cal):], about, nil
	}
	for _, o := range cal {
		calPred = append(calPred, m.Predict(o))
	}
	for _, o := range test {
		testPred = append(testPred, m.Predict(o))
	}
	return calPred, testPred, about, nil
}

// pointMetrics are the statistics reported without an interval; the
// headline ones, ECE with 15 bins among them, come from bootstrapped.
func withoutClasses(fit, cal []Obs, classes []string) ([]Obs, []Obs, error) {
	if len(classes) == 0 {
		return fit, cal, nil
	}
	keep := func(obs []Obs) []Obs {
		var out []Obs
		for _, o := range obs {
			if !slices.Contains(classes, o.Label) {
				out = append(out, o)
			}
		}
		return out
	}
	fit, cal = keep(fit), keep(cal)
	if len(fit) == 0 || len(cal) == 0 {
		return nil, nil, fmt.Errorf("holding out %v leaves an empty fit or calibration part", classes)
	}
	return fit, cal, nil
}

func pointMetrics(s []Scored) map[string]float64 {
	out := map[string]float64{"n": float64(len(s))}
	for _, m := range eceBins {
		if m != 15 {
			out[fmt.Sprintf("ece_width_%d", m)] = ECE(EqualWidth(s, m))
		}
	}
	d := Decompose(s, EqualWidth(s, 15))
	out["brier_reliability"], out["brier_resolution"], out["brier_uncertainty"], out["brier_within"] = d.Reliability, d.Resolution, d.Uncertainty, d.Within
	out["precision_macro"], out["recall_macro"] = MacroPR(s)
	return out
}

// bootstrapped returns intervals for the headline statistics of every
// calibrator and for the paired differences of ECE and both Brier scores
// between calibrators, all from the same resamples.
func bootstrapped(scored map[string][]Scored, units [][]int, opts Options) ([]string, []Interval) {
	var names []string
	for _, c := range calibrators {
		for _, m := range []string{"accuracy", "ece_width_15", "ece_mass_15", "brier", "brier_multiclass"} {
			names = append(names, c+"|"+m)
		}
	}
	pairs := [][2]string{{"none", "platt"}, {"none", "isotonic"}, {"platt", "isotonic"}}
	paired := []string{"ece_width_15", "brier", "brier_multiclass"}
	for _, m := range paired {
		for _, p := range pairs {
			names = append(names, p[0]+"-"+p[1]+"|"+m)
		}
	}
	stat := func(idx []int) []float64 {
		value := map[string]float64{}
		var v []float64
		for _, c := range calibrators {
			s := make([]Scored, len(idx))
			for i, j := range idx {
				s[i] = scored[c][j]
			}
			value[c+"|ece_width_15"], value[c+"|brier"], value[c+"|brier_multiclass"] = ECE(EqualWidth(s, 15)), Brier(s), MulticlassBrier(s)
			v = append(v, Accuracy(s), value[c+"|ece_width_15"], ECE(EqualMass(s, 15)), value[c+"|brier"], value[c+"|brier_multiclass"])
		}
		for _, m := range paired {
			for _, p := range pairs {
				v = append(v, value[p[0]+"|"+m]-value[p[1]+"|"+m])
			}
		}
		return v
	}
	return names, Bootstrap(units, stat, opts.Resamples, opts.Seed, 0.95)
}

// units groups test observations for resampling: each on its own, or all of
// one host together.
func units(test []Obs, unit string) [][]int {
	if unit == "observation" {
		u := make([][]int, len(test))
		for i := range test {
			u[i] = []int{i}
		}
		return u
	}
	byHost := map[string][]int{}
	var hosts []string
	for i, o := range test {
		if byHost[o.Host] == nil {
			hosts = append(hosts, o.Host)
		}
		byHost[o.Host] = append(byHost[o.Host], i)
	}
	sort.Strings(hosts)
	u := make([][]int, len(hosts))
	for i, h := range hosts {
		u[i] = byHost[h]
	}
	return u
}

func classCounts(parts ...[]Obs) map[string][3]int {
	out := map[string][3]int{}
	for i, p := range parts {
		for _, o := range p {
			c := out[o.Label]
			c[i]++
			out[o.Label] = c
		}
	}
	return out
}

func taus() []float64 {
	var t []float64
	for i := 0; i <= 100; i++ {
		t = append(t, float64(i)/100)
	}
	return t
}

func with(base map[string]any, kv ...any) map[string]any {
	m := map[string]any{}
	for k, v := range base {
		m[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func nanToNil(v float64) any {
	if v != v {
		return nil
	}
	return v
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// writeParquet writes rows as JSON lines and has DuckDB turn them into a
// Parquet file next to them.
func writeParquet(dir, name string, rows []map[string]any) error {
	tmp := filepath.Join(dir, name+".jsonl")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, r := range rows {
		if err := enc.Encode(r); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = sh.Out(dir, nil, "duckdb", "-c", "COPY (SELECT * FROM read_json_auto('"+name+".jsonl')) TO '"+name+".parquet' (FORMAT parquet)")
	return err
}
