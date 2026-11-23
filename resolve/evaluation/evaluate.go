// Package evaluation runs the resolver's actions: evaluate on a labelled
// run, measure a saved model on another, apply it to an unlabelled one.
package evaluation

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/RealSocius/tlsinv/resolve/dataset"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

// Files and directories of a result.
const (
	resolveDirectory = "resolve"
	configFile       = "config.json"
	modelFile        = "model.json"
)

func Evaluate(recording run.Run, options model.EvaluationOptions, progress io.Writer) (string, error) {
	if err := validateUnit(options.Unit); err != nil {
		return "", err
	}

	handshakes, err := dataset.Load(recording.Directory, options.StacksCSV, options.Level)
	if err != nil {
		return "", err
	}

	code, err := run.CurrentCode()
	if err != nil {
		return "", err
	}

	resultDirectory, err := makeResultDirectory(recording, evaluationName(options))
	if err != nil {
		return "", err
	}

	fitPart, calibrationPart, testPart, err := splitParts(handshakes, options.Split, options.Window, options.Holdout)
	if err != nil {
		return "", err
	}

	fmt.Fprintf(progress, "%d fit, %d calibrate, %d test observations\n", len(fitPart), len(calibrationPart), len(testPart))

	collected, err := fitGrid(fitPart, calibrationPart, testPart, options.Alpha, options.Bootstrap())
	if err != nil {
		return "", err
	}

	config := configHeader(recording, code)
	maps.Copy(config, map[string]any{
		"split":       options.Split,
		"stacks":      options.StacksCSV,
		"level":       options.Level,
		"window":      options.Window.String(),
		"resamples":   options.Resamples,
		"unit":        options.Unit,
		"seed":        options.Seed,
		"alpha_fixed": options.Alpha,
		"holdout":     options.Holdout,
		"handshakes":  len(handshakes),
		"parts": map[string]any{
			"fit":       len(fitPart),
			"calibrate": len(calibrationPart),
			"test":      len(testPart),
			"classes":   classCounts(fitPart, calibrationPart, testPart),
		},
		"fitted": collected.Fitted,
	})
	if err := run.WriteJSON(filepath.Join(resultDirectory, configFile), config); err != nil {
		return "", err
	}

	if err := writeSaved(resultDirectory, model.SavedModel{
		Run:       recording.ID(),
		Code:      code,
		Level:     options.Level,
		Window:    options.Window.String(),
		Alpha:     options.Alpha,
		Fit:       fitPart,
		Calibrate: calibrationPart,
	}); err != nil {
		return "", err
	}

	return resultDirectory, collected.Write(resultDirectory)
}

// splitParts divides the handshakes into the split's parts, folds repeats
// within each part and drops the holdout classes from fitting and calibration.
// Folding after the split keeps a time boundary inside a fold window from
// moving test observations into calibration.
func splitParts(
	handshakes []model.Observation,
	split model.Split,
	window time.Duration,
	holdout []string,
) (fitPart, calibrationPart, testPart []model.Observation, err error) {
	fitPart, calibrationPart, testPart, err = dataset.ApplySplit(split, handshakes)
	if err != nil {
		return nil, nil, nil, err
	}

	fitPart = dataset.Deduplicate(fitPart, model.DeduplicationFeatures, window)
	calibrationPart = dataset.Deduplicate(calibrationPart, model.DeduplicationFeatures, window)
	testPart = dataset.Deduplicate(testPart, model.DeduplicationFeatures, window)

	if fitPart, calibrationPart, err = dataset.WithoutClasses(fitPart, calibrationPart, holdout); err != nil {
		return nil, nil, nil, err
	}

	return fitPart, calibrationPart, testPart, nil
}

func validateUnit(unit string) error {
	if unit != model.UnitObservation && unit != model.UnitHost {
		return fmt.Errorf("bootstrap unit %q: use observation or host", unit)
	}

	return nil
}

func makeResultDirectory(recording run.Run, name string) (string, error) {
	resultDirectory := recording.Path(run.Derived, resolveDirectory, name)
	return resultDirectory, os.MkdirAll(resultDirectory, 0o755)
}

// configHeader is what every config.json starts with: the run and the code that wrote it.
func configHeader(recording run.Run, code run.Code) map[string]any {
	return map[string]any{
		"run":    recording.ID(),
		"tlsinv": code,
	}
}

func evaluationName(options model.EvaluationOptions) string {
	name := options.Split.Name + "-" + options.Level
	for _, class := range options.Holdout {
		name += "-without-" + class
	}

	if options.Alpha > 0 {
		name += "-alpha-" + strconv.FormatFloat(options.Alpha, 'g', -1, 64)
	}

	return name + unitSuffix(options.Unit)
}

// unitSuffix names a bootstrap unit other than the default in a result directory.
func unitSuffix(unit string) string {
	if unit == model.UnitObservation {
		return ""
	}

	return "-by-" + unit
}

// classCounts counts each class in the fit, calibration and test part, in that order.
func classCounts(fitPart, calibrationPart, testPart []model.Observation) map[string][3]int {
	counts := map[string][3]int{}
	for partIndex, part := range [][]model.Observation{fitPart, calibrationPart, testPart} {
		addPartCounts(counts, partIndex, part)
	}

	return counts
}

func addPartCounts(counts map[string][3]int, partIndex int, part []model.Observation) {
	for _, connection := range part {
		classCount := counts[connection.Label]
		classCount[partIndex]++
		counts[connection.Label] = classCount
	}
}
