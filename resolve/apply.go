package resolve

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// savedModel is everything needed to rebuild the fitted models and
// calibrators exactly: the fit and calibration observations of the lab and
// how they were cut. Applying a model refits from them, so a run elsewhere
// gets the lab's model without a single label of its own (D02).
type savedModel struct {
	Run       string        `json:"run"`
	Code      run.Code      `json:"tlsinv"`
	Level     string        `json:"level"`
	Window    string        `json:"window"`
	Alpha     float64       `json:"alpha_fixed"`
	Fit       []observation `json:"fit"`
	Calibrate []observation `json:"calibrate"`
}

// Apply predicts every handshake of run with the models saved in modelDir.
// Without labels, the source address stands for the host and the true class
// is empty; repeated observations are folded in the model's window.
func Apply(r run.Run, modelDir string, progress io.Writer) (string, error) {
	saved, window, err := readSaved(modelDir)
	if err != nil {
		return "", err
	}
	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}
	obs, err := loadUnlabelled(r.Dir, window)
	if err != nil {
		return "", err
	}
	obs = dedup(obs, regimes[len(regimes)-1].feats, window)
	fmt.Fprintf(progress, "%d observations after folding repeats in %s\n", len(obs), window)
	out := r.Path("derived", "resolve", "apply-"+saved.Run+"-"+filepath.Base(modelDir))
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	var predictions []map[string]any
	for _, reg := range regimes {
		for _, name := range models {
			calPred, preds, _, err := fitAndPredict(name, saved.Fit, saved.Calibrate, obs, reg.feats, saved.Alpha)
			if err != nil {
				return "", fmt.Errorf("%s %s: %w", reg.name, name, err)
			}
			z := make([]float64, len(saved.Calibrate))
			right := make([]bool, len(saved.Calibrate))
			for i, p := range calPred {
				class, _, lo := p.top()
				z[i], right[i] = lo, class == saved.Calibrate[i].Label
			}
			platt, err := fitPlatt(z, right)
			if err != nil {
				return "", err
			}
			iso := fitIsotonic(z, right)
			for i, p := range preds {
				class, conf, lo := p.top()
				row := map[string]any{"model": name, "regime": reg.name, "host": obs[i].Host, "t": obs[i].T,
					"ja4": obs[i].F[featJA4], "ja4s": obs[i].F[featJA4S], "port": obs[i].F[featPort], "sni": obs[i].F[featSNI],
					"pred": class, "p": conf, "q_platt": platt.Map(lo), "q_isotonic": iso.Map(lo), "log_odds": clampLogOdds(lo)}
				predictions = append(predictions, row)
			}
		}
	}
	if err := writeJSON(filepath.Join(out, "config.json"), map[string]any{"run": r.ID(), "tlsinv": code, "model": modelDir,
		"model_run": saved.Run, "model_tlsinv": saved.Code, "window": saved.Window, "observations": len(obs)}); err != nil {
		return "", err
	}
	return out, writeParquet(out, "predictions", predictions)
}

// Test measures the saved model on the labelled handshakes of another run,
// refitted from the saved lab data alone: nothing of the tested run is used
// for fitting, calibrating or choosing alpha (D02, D79). Labels are mapped
// to the model's level through opts.StacksCSV.
func Test(r run.Run, modelDir string, opts Options, progress io.Writer) (string, error) {
	if opts.Unit != "observation" && opts.Unit != "host" {
		return "", fmt.Errorf("bootstrap unit %q: use observation or host", opts.Unit)
	}
	saved, window, err := readSaved(modelDir)
	if err != nil {
		return "", err
	}
	all, err := load(r.Dir, opts.StacksCSV, saved.Level)
	if err != nil {
		return "", err
	}
	test := dedup(all, regimes[len(regimes)-1].feats, window)
	fmt.Fprintf(progress, "%d test observations after folding repeats in %s\n", len(test), window)
	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}
	opts.Alpha = saved.Alpha
	name := "test-" + saved.Run + "-" + filepath.Base(modelDir)
	if opts.Unit != "observation" {
		name += "-by-" + opts.Unit
	}
	out := r.Path("derived", "resolve", name)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	var res results
	for _, reg := range regimes {
		for _, m := range models {
			if err := res.add(reg, m, saved.Fit, saved.Calibrate, test, opts); err != nil {
				return "", err
			}
		}
	}
	if err := writeJSON(filepath.Join(out, "config.json"), map[string]any{"run": r.ID(), "tlsinv": code, "model": modelDir,
		"model_run": saved.Run, "model_tlsinv": saved.Code, "level": saved.Level, "window": saved.Window, "stacks": opts.StacksCSV,
		"resamples": opts.Resamples, "unit": opts.Unit, "seed": opts.Seed, "handshakes": len(all), "test": len(test),
		"classes": classCounts(saved.Fit, saved.Calibrate, test), "fitted": res.fitted}); err != nil {
		return "", err
	}
	return out, res.write(out)
}

func readSaved(modelDir string) (savedModel, time.Duration, error) {
	var saved savedModel
	data, err := os.ReadFile(filepath.Join(modelDir, "model.json"))
	if err != nil {
		return saved, 0, err
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return saved, 0, err
	}
	window, err := time.ParseDuration(saved.Window)
	return saved, window, err
}

// loadUnlabelled keeps only the first handshake per host, window and feature
// values, which dedup would keep anyway: a long site run holds tens of millions
// of repeats that need not pass through memory.
func loadUnlabelled(runDir string, window time.Duration) ([]observation, error) {
	out, err := sh.Out(runDir, nil, "duckdb", "-json", "-c", `SELECT ts, "id.orig_h" AS host, ja4, coalesce(ja4s, '') AS ja4s,
		CAST("id.resp_p" AS VARCHAR) AS port, coalesce(server_name, '') AS sni
		FROM 'derived/ssl.parquet' WHERE ja4 IS NOT NULL
		QUALIFY row_number() OVER (PARTITION BY "id.orig_h", floor(ts / `+strconv.FormatFloat(window.Seconds(), 'f', -1, 64)+`), ja4, ja4s, "id.resp_p", server_name ORDER BY ts, uid) = 1
		ORDER BY ts, uid`)
	if err != nil {
		return nil, fmt.Errorf("%s: %w (run 'tlsinv process' first)", runDir, err)
	}
	var rows []struct {
		TS                         float64
		Host, JA4, JA4S, Port, SNI string
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, err
	}
	obs := make([]observation, len(rows))
	for i, r := range rows {
		obs[i] = observation{Host: r.Host, T: r.TS, F: [nFeatures]string{r.JA4, r.JA4S, r.Port, r.SNI}}
	}
	return obs, nil
}
