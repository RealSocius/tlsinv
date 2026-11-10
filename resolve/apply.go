package resolve

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// SavedModel is everything needed to rebuild the fitted models and
// calibrators exactly: the fit and calibration observations of the lab and
// how they were cut. Applying a model refits from them, so a run elsewhere
// gets the lab's model without a single label of its own (D02).
type SavedModel struct {
	Run       string   `json:"run"`
	Code      run.Code `json:"tlsinv"`
	Level     string   `json:"level"`
	Window    string   `json:"window"`
	Alpha     float64  `json:"alpha_fixed"`
	Fit       []Obs    `json:"fit"`
	Calibrate []Obs    `json:"calibrate"`
}

// Apply predicts every handshake of run with the models saved in modelDir.
// Without labels, the source address stands for the host and the true class
// is empty; repeated observations are folded in the model's window.
func Apply(r run.Run, modelDir string, progress io.Writer) (string, error) {
	data, err := os.ReadFile(filepath.Join(modelDir, "model.json"))
	if err != nil {
		return "", err
	}
	var saved SavedModel
	if err := json.Unmarshal(data, &saved); err != nil {
		return "", err
	}
	window, err := time.ParseDuration(saved.Window)
	if err != nil {
		return "", err
	}
	obs, err := loadUnlabelled(r.Dir)
	if err != nil {
		return "", err
	}
	obs = Dedup(obs, Regimes[len(Regimes)-1].Feats, window)
	fmt.Fprintf(progress, "%d observations after folding repeats in %s\n", len(obs), window)
	out := r.Path("derived", "resolve", "apply-"+saved.Run+"-"+filepath.Base(modelDir))
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	var predictions []map[string]any
	for _, reg := range Regimes {
		for _, name := range models {
			calPred, preds, _, err := fitAndPredict(name, saved.Fit, saved.Calibrate, obs, reg.Feats, saved.Alpha)
			if err != nil {
				return "", fmt.Errorf("%s %s: %w", reg.Name, name, err)
			}
			z := make([]float64, len(saved.Calibrate))
			right := make([]bool, len(saved.Calibrate))
			for i, p := range calPred {
				class, _, lo := p.Top()
				z[i], right[i] = lo, class == saved.Calibrate[i].Label
			}
			platt, err := FitPlatt(z, right)
			if err != nil {
				return "", err
			}
			iso := FitIsotonic(z, right)
			for i, p := range preds {
				class, conf, lo := p.Top()
				row := map[string]any{"model": name, "regime": reg.Name, "host": obs[i].Host, "t": obs[i].T,
					"ja4": obs[i].F[featJA4], "ja4s": obs[i].F[featJA4S], "port": obs[i].F[featPort], "sni": obs[i].F[featSNI],
					"pred": class, "p": conf, "q_platt": platt.Map(lo), "q_isotonic": iso.Map(lo), "log_odds": clampLogOdds(lo)}
				predictions = append(predictions, row)
			}
		}
	}
	if err := writeJSON(filepath.Join(out, "config.json"), map[string]any{"run": r.ID(), "model": modelDir,
		"model_run": saved.Run, "model_tlsinv": saved.Code, "window": saved.Window, "observations": len(obs)}); err != nil {
		return "", err
	}
	return out, writeParquet(out, "predictions", predictions)
}

func loadUnlabelled(runDir string) ([]Obs, error) {
	out, err := sh.Out(runDir, nil, "duckdb", "-json", "-c", `SELECT ts, "id.orig_h" AS host, ja4, coalesce(ja4s, '') AS ja4s,
		CAST("id.resp_p" AS VARCHAR) AS port, coalesce(server_name, '') AS sni
		FROM 'derived/ssl.parquet' WHERE ja4 IS NOT NULL ORDER BY ts, uid`)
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
	obs := make([]Obs, len(rows))
	for i, r := range rows {
		obs[i] = Obs{Host: r.Host, T: r.TS, F: [nFeatures]string{r.JA4, r.JA4S, r.Port, r.SNI}}
	}
	return obs, nil
}
