package evaluation

import (
	"fmt"
	"io"
	"maps"
	"path/filepath"

	"github.com/RealSocius/tlsinv/resolve/dataset"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

func MeasureSaved(
	recording run.Run,
	modelDirectory string,
	stacksFile string,
	settings model.BootstrapSettings,
	progress io.Writer,
) (string, error) {
	if err := validateUnit(settings.Unit); err != nil {
		return "", err
	}

	saved, window, err := readSaved(modelDirectory)
	if err != nil {
		return "", err
	}

	handshakes, err := dataset.Load(recording.Directory, stacksFile, saved.Level)
	if err != nil {
		return "", err
	}

	testPart := dataset.Deduplicate(handshakes, model.DeduplicationFeatures, window)
	fmt.Fprintf(progress, "%d test observations after folding repeats in %s\n", len(testPart), window)

	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}

	resultDirectory, err := makeResultDirectory(recording, "test-"+saved.Run+"-"+filepath.Base(modelDirectory)+unitSuffix(settings.Unit))
	if err != nil {
		return "", err
	}

	collected, err := fitGrid(saved.Fit, saved.Calibrate, testPart, saved.Alpha, settings)
	if err != nil {
		return "", err
	}

	config := savedModelConfig(recording, code, modelDirectory, saved)
	maps.Copy(config, map[string]any{
		"level":      saved.Level,
		"stacks":     stacksFile,
		"resamples":  settings.Resamples,
		"unit":       settings.Unit,
		"seed":       settings.Seed,
		"handshakes": len(handshakes),
		"test":       len(testPart),
		"classes":    classCounts(saved.Fit, saved.Calibrate, testPart),
		"fitted":     collected.Fitted,
	})
	if err := run.WriteJSON(filepath.Join(resultDirectory, configFile), config); err != nil {
		return "", err
	}

	return resultDirectory, collected.Write(resultDirectory)
}
