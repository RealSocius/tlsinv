package pipeline

import (
	"os"
	"slices"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// RunState says whether a run is still being written, was given up, or is
// complete.
type RunState string

const (
	StateRecording RunState = "recording"
	StateAborted   RunState = "aborted"
	StateSealed    RunState = "sealed"
)

// RunStatus is a run as a front end shows it: its state and which steps
// produced output.
type RunStatus struct {
	run.Run
	Pcaps   int
	State   RunState
	Aborted string
	Done    map[Step]bool
}

// Runs lists the server's runs, newest first.
func Runs(dataServer *server.Server) ([]RunStatus, error) {
	location := LocationOf(dataServer)
	runs, err := run.ListIn(location.DataDirectory())
	if err != nil {
		return nil, err
	}

	statuses := make([]RunStatus, 0, len(runs))
	for _, recording := range slices.Backward(runs) {
		status, err := runStatus(location, recording)
		if err != nil {
			return nil, err
		}

		statuses = append(statuses, status)
	}

	return statuses, nil
}

func runStatus(location Location, recording run.Run) (RunStatus, error) {
	pcaps, err := location.PcapCount(recording)
	if err != nil {
		return RunStatus{}, err
	}

	var abortedMeta struct {
		Aborted string `json:"aborted"`
	}
	if err := recording.ReadMeta(&abortedMeta); err != nil {
		return RunStatus{}, err
	}

	state := StateSealed
	switch {
	case recording.Recording():
		state = StateRecording
	case abortedMeta.Aborted != "":
		state = StateAborted
	}

	return RunStatus{
		Run:     recording,
		Pcaps:   pcaps,
		State:   state,
		Aborted: abortedMeta.Aborted,
		Done:    stepsDone(recording),
	}, nil
}

// stepsDone marks each step whose output file the run has.
func stepsDone(recording run.Run) map[Step]bool {
	done := map[Step]bool{}
	for step, outputFile := range stepOutputs {
		_, err := os.Stat(recording.Path(outputFile))
		done[step] = err == nil
	}

	return done
}
