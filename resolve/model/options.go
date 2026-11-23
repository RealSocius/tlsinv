package model

import "time"

const (
	UnitObservation = "observation"
	UnitHost        = "host"
)

const (
	LevelProgram = "program"
	LevelStack   = "stack"
)

// EvaluationOptions are everything an evaluation depends on besides the run
// itself; all of it is written next to the results.
//
// Fields:
//   - Alpha: fixes the smoothing in advance; 0 chooses it on the fit part.
//   - Holdout: classes kept out of fitting and calibration that stay in the
//     test part, where every prediction of them is wrong by construction; it
//     shows how confident the model is about what it does not know.
type EvaluationOptions struct {
	Split     Split
	StacksCSV string
	Level     string
	Window    time.Duration
	Resamples int
	Unit      string
	Seed      uint64
	Alpha     float64
	Holdout   []string
}

// BootstrapSettings are how the test part is resampled for the intervals.
type BootstrapSettings struct {
	Resamples int
	Unit      string
	Seed      uint64
}

func (options EvaluationOptions) Bootstrap() BootstrapSettings {
	return BootstrapSettings{
		Resamples: options.Resamples,
		Unit:      options.Unit,
		Seed:      options.Seed,
	}
}
