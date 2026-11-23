package classifier

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/resolve/model"
)

//go:embed boost/Dockerfile
var boostDockerfile []byte

//go:embed boost/boost.py
var boostScript []byte

// boost fits scikit-learn's gradient boosting on fitPart and predicts observations, in the pinned container.
//
// A value not seen in fitting is passed as missing.
//
// Files in the work directory:
//   - fit.csv, predict.csv: written here, one feature per column, the label last in fit.csv.
//   - proba.csv: written by boost.py, a header of classes and one row per observation.
//   - versions.txt: written by boost.py, the library versions.
func boost(fitPart, observations []model.Observation, features []int) ([]Prediction, string, error) {
	if err := docker.EnsureImage(docker.BoostImage, boostDockerfile); err != nil {
		return nil, "", err
	}

	workDirectory, err := os.MkdirTemp("", "tlsinv-boost-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(workDirectory)

	if err := os.WriteFile(filepath.Join(workDirectory, "boost.py"), boostScript, 0o644); err != nil {
		return nil, "", err
	}

	if err := writeRows(filepath.Join(workDirectory, "fit.csv"), fitPart, features, true); err != nil {
		return nil, "", err
	}

	if err := writeRows(filepath.Join(workDirectory, "predict.csv"), observations, features, false); err != nil {
		return nil, "", err
	}

	if _, err := shell.Out("", nil, "docker", "run", "--rm", "-v", workDirectory+":/work", docker.BoostImage, "python3", "/work/boost.py", "/work"); err != nil {
		return nil, "", err
	}

	probabilityFile, err := os.Open(filepath.Join(workDirectory, "proba.csv"))
	if err != nil {
		return nil, "", err
	}
	defer probabilityFile.Close()

	probabilityRows, err := csv.NewReader(probabilityFile).ReadAll()
	if err != nil {
		return nil, "", err
	}

	if len(probabilityRows)-1 != len(observations) {
		return nil, "", fmt.Errorf("boost: %d predictions for %d observations", len(probabilityRows)-1, len(observations))
	}

	classes := probabilityRows[0]
	predictions := make([]Prediction, len(observations))
	for i, probabilityRow := range probabilityRows[1:] {
		logPosteriors, err := parseLogPosteriors(probabilityRow, len(classes))
		if err != nil {
			return nil, "", err
		}

		predictions[i] = Prediction{Classes: classes, LogPosteriors: logPosteriors}
	}

	versions, err := os.ReadFile(filepath.Join(workDirectory, "versions.txt"))

	return predictions, string(versions), err
}

func parseLogPosteriors(probabilityRow []string, classCount int) ([]float64, error) {
	logPosteriors := make([]float64, classCount)
	for k, cell := range probabilityRow {
		probability, err := strconv.ParseFloat(cell, 64)
		if err != nil {
			return nil, err
		}

		logPosteriors[k] = math.Log(probability)
	}

	return logPosteriors, nil
}
