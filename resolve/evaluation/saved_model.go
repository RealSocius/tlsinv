package evaluation

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

func writeSaved(resultDirectory string, saved model.SavedModel) error {
	return run.WriteJSON(filepath.Join(resultDirectory, modelFile), saved)
}

func readSaved(modelDirectory string) (model.SavedModel, time.Duration, error) {
	var saved model.SavedModel
	modelJSON, err := os.ReadFile(filepath.Join(modelDirectory, modelFile))
	if err != nil {
		return saved, 0, err
	}

	if err := json.Unmarshal(modelJSON, &saved); err != nil {
		return saved, 0, err
	}

	window, err := time.ParseDuration(saved.Window)

	return saved, window, err
}

// savedModelConfig is the config.json header of a result that uses a saved model.
func savedModelConfig(recording run.Run, code run.Code, modelDirectory string, saved model.SavedModel) map[string]any {
	config := configHeader(recording, code)
	maps.Copy(config, map[string]any{
		"model":        modelDirectory,
		"model_run":    saved.Run,
		"model_tlsinv": saved.Code,
		"window":       saved.Window,
	})

	return config
}
