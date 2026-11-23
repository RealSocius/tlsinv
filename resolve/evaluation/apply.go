package evaluation

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/RealSocius/tlsinv/resolve/calibration"
	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/dataset"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/resolve/results"
	"github.com/RealSocius/tlsinv/run"
)

func Apply(recording run.Run, modelDirectory string, progress io.Writer) (string, error) {
	saved, window, err := readSaved(modelDirectory)
	if err != nil {
		return "", err
	}

	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}

	observations, err := dataset.LoadUnlabelled(recording.Directory, window)
	if err != nil {
		return "", err
	}

	observations = dataset.Deduplicate(observations, model.DeduplicationFeatures, window)
	fmt.Fprintf(progress, "%d observations after folding repeats in %s\n", len(observations), window)

	resultDirectory, err := makeResultDirectory(recording, "apply-"+saved.Run+"-"+filepath.Base(modelDirectory))
	if err != nil {
		return "", err
	}

	var predictions []map[string]any
	for _, regime := range model.Regimes {
		rows, err := applyRegime(regime, saved, observations)
		if err != nil {
			return "", err
		}

		predictions = append(predictions, rows...)
	}

	config := savedModelConfig(recording, code, modelDirectory, saved)
	config["observations"] = len(observations)
	if err := run.WriteJSON(filepath.Join(resultDirectory, configFile), config); err != nil {
		return "", err
	}

	return resultDirectory, results.WriteParquet(resultDirectory, results.PredictionsTable, predictions)
}

func applyRegime(regime model.FeatureRegime, saved model.SavedModel, observations []model.Observation) ([]map[string]any, error) {
	var rows []map[string]any
	for _, name := range classifier.Names {
		modelRows, err := applyModel(regime, name, saved, observations)
		if err != nil {
			return nil, err
		}

		rows = append(rows, modelRows...)
	}

	return rows, nil
}

func applyModel(regime model.FeatureRegime, name string, saved model.SavedModel, observations []model.Observation) ([]map[string]any, error) {
	calibrationPredictions, predictions, _, err := classifier.FitAndPredict(name, saved.Fit, saved.Calibrate, observations, regime.Features, saved.Alpha)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", regime.Name, name, err)
	}

	platt, isotonicRegression, err := calibration.Fit(calibrationPredictions, saved.Calibrate)
	if err != nil {
		return nil, err
	}

	return results.AppliedPredictionRows(modelTag(regime, name), observations, predictions, platt, isotonicRegression), nil
}
