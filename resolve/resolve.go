// Package resolve states, calibrated, which stack opened a connection and measures that statement.
//
// Entry points:
//   - Evaluate: fit, calibrate and measure on one labelled run.
//   - Apply: predict another run with a saved model.
//   - MeasureSaved: measure a saved model on another labelled run.
//
// See README.md in this directory.
package resolve

import (
	"io"

	"github.com/RealSocius/tlsinv/resolve/dataset"
	"github.com/RealSocius/tlsinv/resolve/evaluation"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

// Bootstrap units: every test observation on its own, or all of one host.
const (
	UnitObservation = model.UnitObservation
	UnitHost        = model.UnitHost
)

// Label levels: the process name itself, or its TLS stack from the stacks file.
const (
	LevelProgram = model.LevelProgram
	LevelStack   = model.LevelStack
)

type (
	EvaluationOptions = model.EvaluationOptions
	BootstrapSettings = model.BootstrapSettings
	Split             = model.Split
)

// Evaluate fits every model in every regime on the fit part, fits both
// calibrators on the calibration part, and measures on the test part only.
func Evaluate(recording run.Run, options EvaluationOptions, progress io.Writer) (string, error) {
	return evaluation.Evaluate(recording, options, progress)
}

// Apply predicts every handshake of the recording with the models saved in
// modelDirectory.
//
// Without labels:
//   - the source address stands for the host and the true class is empty;
//   - repeated observations are folded in the model's window.
func Apply(recording run.Run, modelDirectory string, progress io.Writer) (string, error) {
	return evaluation.Apply(recording, modelDirectory, progress)
}

// MeasureSaved measures the saved model on the labelled handshakes of another run.
//
// Rules:
//   - the models are refitted from the saved lab data alone: nothing of the
//     tested run is used for fitting, calibrating or choosing alpha;
//   - labels are mapped to the model's level through stacksFile;
//   - of the other options only the bootstrap ones are read.
func MeasureSaved(
	recording run.Run,
	modelDirectory string,
	stacksFile string,
	settings BootstrapSettings,
	progress io.Writer,
) (string, error) {
	return evaluation.MeasureSaved(recording, modelDirectory, stacksFile, settings, progress)
}

// ReadSplit reads a split file and requires its name.
func ReadSplit(path string) (Split, error) { return dataset.ReadSplit(path) }
