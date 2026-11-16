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

	"github.com/RealSocius/tlsinv/internal/duck"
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
	// test part, where every prediction of them is wrong by construction: it
	// shows how confident the model is about what it does not know.
	Holdout []string
}

// Bootstrap units: every test observation on its own, or all of one host.
const (
	UnitObservation = "observation"
	UnitHost        = "host"
)

const (
	modelNB           = "nb"
	modelNBUnweighted = "nb-w1"
	modelMajority     = "majority"
	modelBoost        = "boost"
)

var models = []string{modelNB, modelNBUnweighted, modelMajority, modelBoost}

const (
	calNone     = "none"
	calPlatt    = "platt"
	calIsotonic = "isotonic"
)

var calibrators = []string{calNone, calPlatt, calIsotonic}

// eceBins are the bin counts ECE is reported for; 15 is the reference value
// of Guo et al. (2017), the others show how much the value depends on it.
var eceBins = []int{5, 10, 15, 20, 30}

// Evaluate fits every model in every regime on the fit part, fits both
// calibrators on the calibration part, and measures on the test part only.
func Evaluate(r run.Run, opts Options, progress io.Writer) (string, error) {
	if err := validateUnit(opts.Unit); err != nil {
		return "", err
	}
	all, err := load(r.Dir, opts.StacksCSV, opts.Level)
	if err != nil {
		return "", err
	}
	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}
	out, err := makeResultDir(r, evaluationName(opts))
	if err != nil {
		return "", err
	}
	config := map[string]any{"run": r.ID(), "tlsinv": code, "split": opts.Split, "stacks": opts.StacksCSV,
		"level": opts.Level, "window": opts.Window.String(), "resamples": opts.Resamples, "unit": opts.Unit,
		"seed": opts.Seed, "alpha_fixed": opts.Alpha, "holdout": opts.Holdout, "handshakes": len(all)}
	fit, cal, test, err := opts.Split.apply(dedup(all, dedupFeats, opts.Window))
	if err != nil {
		return "", err
	}
	if fit, cal, err = withoutClasses(fit, cal, opts.Holdout); err != nil {
		return "", err
	}
	config["parts"] = map[string]any{"fit": len(fit), "calibrate": len(cal), "test": len(test), "classes": classCounts(fit, cal, test)}
	fmt.Fprintf(progress, "%d fit, %d calibrate, %d test observations\n", len(fit), len(cal), len(test))
	res, err := fitGrid(fit, cal, test, opts)
	if err != nil {
		return "", err
	}
	config["fitted"] = res.fitted
	if err := run.WriteJSON(filepath.Join(out, "config.json"), config); err != nil {
		return "", err
	}
	if err := run.WriteJSON(filepath.Join(out, "model.json"), savedModel{Run: r.ID(), Code: code, Level: opts.Level,
		Window: opts.Window.String(), Alpha: opts.Alpha, Fit: fit, Calibrate: cal}); err != nil {
		return "", err
	}
	return out, res.write(out)
}

func validateUnit(unit string) error {
	if unit != UnitObservation && unit != UnitHost {
		return fmt.Errorf("bootstrap unit %q: use observation or host", unit)
	}
	return nil
}

func evaluationName(opts Options) string {
	name := opts.Split.Name + "-" + opts.Level
	for _, h := range opts.Holdout {
		name += "-without-" + h
	}
	if opts.Alpha > 0 {
		name += "-alpha-" + strconv.FormatFloat(opts.Alpha, 'g', -1, 64)
	}
	if opts.Unit != UnitObservation {
		name += "-by-" + opts.Unit
	}
	return name
}

func makeResultDir(r run.Run, name string) (string, error) {
	out := r.Path(run.Derived, "resolve", name)
	return out, os.MkdirAll(out, 0o755)
}

func fitGrid(fit, cal, test []observation, opts Options) (results, error) {
	var res results
	for _, reg := range regimes {
		for _, name := range models {
			if err := res.add(reg, name, fit, cal, test, opts); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// results collect the rows of one evaluation, one regime and model at a time.
type results struct {
	predictions, calibration, metrics, reliability, coverage, fitted []map[string]any
}

// add fits a model of one regime on fit, both calibrators on cal, and
// measures on test.
func (res *results) add(reg regime, name string, fit, cal, test []observation, opts Options) error {
	seen := map[string]bool{}
	for _, o := range fit {
		seen[o.F[featJA4]] = true
	}
	calPred, testPred, about, err := fitAndPredict(name, fit, cal, test, reg.feats, opts.Alpha)
	if err != nil {
		return fmt.Errorf("%s %s: %w", reg.name, name, err)
	}
	about["model"], about["regime"] = name, reg.name
	res.addCalibration(reg, name, calPred, cal)
	platt, iso, err := fitCalibrators(calPred, cal)
	if err != nil {
		return fmt.Errorf("%s %s: %w", reg.name, name, err)
	}
	about["platt"], about["isotonic"] = platt, iso
	res.fitted = append(res.fitted, about)
	scored := scoreAll(test, testPred, platt, iso)
	tag := map[string]any{"model": name, "regime": reg.name}
	for _, c := range calibrators {
		res.addPredictions(tag, c, scored[c], test, testPred, seen)
		res.addReliability(tag, c, scored[c])
		res.addCoverage(tag, c, scored[c])
		res.addPointMetrics(tag, c, scored[c])
	}
	res.addIntervals(tag, scored, test, opts)
	return nil
}

func (res *results) addCalibration(reg regime, name string, calPred []prediction, cal []observation) {
	for i, p := range calPred {
		class, conf, lo := p.top()
		res.calibration = append(res.calibration, map[string]any{"model": name, "regime": reg.name, "host": cal[i].Host,
			"t": cal[i].T, "true": cal[i].Label, "pred": class, "p": conf, "log_odds": clampLogOdds(lo), "correct": class == cal[i].Label})
	}
}

func fitCalibrators(calPred []prediction, cal []observation) (plattScaling, isotonic, error) {
	z := make([]float64, len(cal))
	right := make([]bool, len(cal))
	for i, p := range calPred {
		class, _, lo := p.top()
		z[i], right[i] = lo, class == cal[i].Label
	}
	platt, err := fitPlatt(z, right)
	if err != nil {
		return platt, isotonic{}, err
	}
	return platt, fitIsotonic(z, right), nil
}

func scoreAll(test []observation, testPred []prediction, platt plattScaling, iso isotonic) map[string][]scoredObservation {
	scored := map[string][]scoredObservation{}
	for _, c := range calibrators {
		m := map[string]calibrator{calNone: uncalibrated{}, calPlatt: platt, calIsotonic: iso}[c]
		for i, p := range testPred {
			scored[c] = append(scored[c], score(test[i], p, m))
		}
	}
	return scored
}

func (res *results) addPredictions(tag map[string]any, c string, scored []scoredObservation, test []observation, testPred []prediction, seen map[string]bool) {
	for i, s := range scored {
		_, _, lo := testPred[i].top()
		res.predictions = append(res.predictions, with(tag, "calibrator", c, "host", s.host, "t", test[i].T,
			"true", s.label, "pred", s.pred, "q", s.q, "log_odds", clampLogOdds(lo), "correct", s.correct,
			"ja4_seen", seen[test[i].F[featJA4]]))
	}
}

func (res *results) addReliability(tag map[string]any, c string, scored []scoredObservation) {
	for _, b := range equalWidth(scored, 15) {
		res.reliability = append(res.reliability, with(tag, "calibrator", c, "binning", "width-15", "lower", b.lower, "upper", b.upper, "n", b.n, "conf", b.conf, "acc", b.acc))
	}
	for _, b := range equalMass(scored, 15) {
		res.reliability = append(res.reliability, with(tag, "calibrator", c, "binning", "mass-15", "lower", b.lower, "upper", b.upper, "n", b.n, "conf", b.conf, "acc", b.acc))
	}
}

func (res *results) addCoverage(tag map[string]any, c string, scored []scoredObservation) {
	for _, p := range accuracyCoverage(scored, taus()) {
		res.coverage = append(res.coverage, with(tag, "calibrator", c, "tau", p.tau, "coverage", p.coverage, "accuracy", p.accuracy, "kept", p.kept))
	}
}

func (res *results) addPointMetrics(tag map[string]any, c string, scored []scoredObservation) {
	for k, v := range pointMetrics(scored) {
		res.metrics = append(res.metrics, with(tag, "calibrator", c, "metric", k, "estimate", v))
	}
}

func (res *results) addIntervals(tag map[string]any, scored map[string][]scoredObservation, test []observation, opts Options) {
	names, intervals := bootstrapped(scored, units(test, opts.Unit), opts)
	for i, iv := range intervals {
		calibrator, metric, _ := strings.Cut(names[i], "|")
		res.metrics = append(res.metrics, with(tag, "calibrator", calibrator, "metric", metric, "estimate", iv.estimate,
			"percentile_lo", iv.percentileLo, "percentile_hi", iv.percentileHi, "bca_lo", nanToNil(iv.bcaLo), "bca_hi", nanToNil(iv.bcaHi),
			"resamples", iv.resamples, "unit", opts.Unit))
	}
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

func fitAndPredict(name string, fit, cal, test []observation, feats []int, fixedAlpha float64) (calPred, testPred []prediction, about map[string]any, err error) {
	about = map[string]any{}
	var m model
	switch name {
	case modelNB, modelNBUnweighted:
		weighted := name == modelNB
		alpha, scores, unscored := fixedAlpha, map[float64]float64{}, 0
		if fixedAlpha == 0 {
			if alpha, scores, unscored, err = selectAlpha(fit, feats, weighted); err != nil {
				return nil, nil, nil, err
			}
		}
		nb := fitNaiveBayes(fit, feats, alpha, weighted)
		weights := map[string]float64{}
		for i, f := range feats {
			weights[featureNames[f]] = nb.weights[i]
		}
		alphaScores := map[string]float64{}
		for a, s := range scores {
			alphaScores[fmt.Sprint(a)] = s
		}
		about["alpha"], about["alpha_scores"], about["alpha_unscored"], about["weights"] = alpha, alphaScores, unscored, weights
		about["alpha_at_grid_edge"] = fixedAlpha == 0 && (alpha == alphaGrid[0] || alpha == alphaGrid[len(alphaGrid)-1])
		m = nb
	case modelMajority:
		m = fitMajority(fit, feats)
	case modelBoost:
		preds, versions, err := boost(fit, append(append([]observation(nil), cal...), test...), feats)
		if err != nil {
			return nil, nil, nil, err
		}
		about["versions"] = versions
		return preds[:len(cal)], preds[len(cal):], about, nil
	}
	for _, o := range cal {
		calPred = append(calPred, m.predict(o))
	}
	for _, o := range test {
		testPred = append(testPred, m.predict(o))
	}
	return calPred, testPred, about, nil
}

func withoutClasses(fit, cal []observation, classes []string) ([]observation, []observation, error) {
	if len(classes) == 0 {
		return fit, cal, nil
	}
	keep := func(obs []observation) []observation {
		var out []observation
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

// pointMetrics are the statistics reported without an interval; the
// headline ones, ECE with 15 bins among them, come from bootstrapped.
func pointMetrics(s []scoredObservation) map[string]float64 {
	out := map[string]float64{"n": float64(len(s))}
	for _, m := range eceBins {
		if m != 15 {
			out[fmt.Sprintf("ece_width_%d", m)] = ece(equalWidth(s, m))
		}
	}
	d := decompose(s, equalWidth(s, 15))
	out["brier_reliability"], out["brier_resolution"], out["brier_uncertainty"], out["brier_within"] = d.reliability, d.resolution, d.uncertainty, d.within
	out["precision_macro"], out["recall_macro"] = macroPR(s)
	return out
}

// bootstrapped returns intervals for the headline statistics of every
// calibrator and for the paired differences of ECE and both Brier scores
// between calibrators, all from the same resamples.
func bootstrapped(scored map[string][]scoredObservation, units [][]int, opts Options) ([]string, []interval) {
	var names []string
	for _, c := range calibrators {
		for _, m := range []string{"accuracy", "ece_width_15", "ece_mass_15", "brier", "brier_multiclass"} {
			names = append(names, c+"|"+m)
		}
	}
	pairs := [][2]string{{calNone, calPlatt}, {calNone, calIsotonic}, {calPlatt, calIsotonic}}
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
			s := make([]scoredObservation, len(idx))
			for i, j := range idx {
				s[i] = scored[c][j]
			}
			value[c+"|ece_width_15"], value[c+"|brier"], value[c+"|brier_multiclass"] = ece(equalWidth(s, 15)), brier(s), multiclassBrier(s)
			v = append(v, accuracy(s), value[c+"|ece_width_15"], ece(equalMass(s, 15)), value[c+"|brier"], value[c+"|brier_multiclass"])
		}
		for _, m := range paired {
			for _, p := range pairs {
				v = append(v, value[p[0]+"|"+m]-value[p[1]+"|"+m])
			}
		}
		return v
	}
	return names, bootstrap(units, stat, opts.Resamples, opts.Seed, 0.95)
}

// units groups test observations for resampling: each on its own, or all of
// one host together.
func units(test []observation, unit string) [][]int {
	if unit == UnitObservation {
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

func classCounts(parts ...[]observation) map[string][3]int {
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
	return duck.Exec(dir, "COPY (SELECT * FROM read_json_auto('"+name+".jsonl')) TO '"+name+".parquet' (FORMAT parquet)")
}
