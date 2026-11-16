package resolve

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/RealSocius/tlsinv"
	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
)

// boost fits scikit-learn's gradient boosting on fit and predicts obs, in
// the pinned container. A value not seen in fitting is passed as missing.
func boost(fit, obs []observation, feats []int) ([]prediction, string, error) {
	if _, err := docker.ImageID(docker.BoostImage); err != nil {
		if err := docker.Build(docker.BoostImage, io.Discard); err != nil {
			return nil, "", err
		}
	}
	work, err := os.MkdirTemp("", "tlsinv-boost-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(work)
	script, err := tlsinv.Files.ReadFile("resolve/boost/boost.py")
	if err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(filepath.Join(work, "boost.py"), script, 0o644); err != nil {
		return nil, "", err
	}
	if err := writeRows(filepath.Join(work, "fit.csv"), fit, feats, true); err != nil {
		return nil, "", err
	}
	if err := writeRows(filepath.Join(work, "predict.csv"), obs, feats, false); err != nil {
		return nil, "", err
	}
	if _, err := sh.Out("", nil, "docker", "run", "--rm", "-v", work+":/work", docker.BoostImage, "python3", "/work/boost.py", "/work"); err != nil {
		return nil, "", err
	}
	f, err := os.Open(filepath.Join(work, "proba.csv"))
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, "", err
	}
	if len(rows)-1 != len(obs) {
		return nil, "", fmt.Errorf("boost: %d predictions for %d observations", len(rows)-1, len(obs))
	}
	classes := rows[0]
	preds := make([]prediction, len(obs))
	for i, r := range rows[1:] {
		logp := make([]float64, len(classes))
		for k, v := range r {
			p, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return nil, "", err
			}
			logp[k] = math.Log(p)
		}
		preds[i] = prediction{classes: classes, logP: logp}
	}
	versions, err := os.ReadFile(filepath.Join(work, "versions.txt"))
	return preds, string(versions), err
}

func writeRows(path string, obs []observation, feats []int, label bool) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	for _, o := range obs {
		row := make([]string, 0, len(feats)+1)
		for _, ft := range feats {
			row = append(row, o.F[ft])
		}
		if label {
			row = append(row, o.Label)
		}
		if err := w.Write(row); err != nil {
			f.Close()
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
