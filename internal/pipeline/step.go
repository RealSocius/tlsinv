// Package pipeline is the steps a run goes through after recording, on
// whichever server holds it.
package pipeline

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/RealSocius/tlsinv/evaluate"
	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// Step is one stage of the pipeline a run goes through after recording.
type Step string

const (
	StepProcess   Step = "process"
	StepLabel     Step = "label"
	StepVerify    Step = "verify"
	StepIntegrity Step = "integrity"
)

// Steps is every step in pipeline order.
var Steps = []Step{StepProcess, StepLabel, StepVerify, StepIntegrity}

// stepOutputs is the file each step leaves behind; its presence marks the
// step done.
var stepOutputs = map[Step]string{
	StepProcess:   run.SSL,
	StepLabel:     run.Labelled,
	StepVerify:    run.JA4Verify,
	StepIntegrity: run.PerHostDay,
}

// RunStep runs one pipeline step and returns what it printed.
func RunStep(config *server.Config, dataServer *server.Server, recording run.Run, step Step) (string, error) {
	expected, err := expectedHosts(dataServer, recording, step)
	if err != nil {
		return "", err
	}

	return LocationOf(dataServer).RunStep(config, recording, step, expected)
}

// expectedHosts are the server's named hosts, which integrity expects on a
// site run because a site run knows no machines.
func expectedHosts(dataServer *server.Server, recording run.Run, step Step) ([]string, error) {
	if recording.Profile() != run.ProfileSite || step != StepIntegrity {
		return nil, nil
	}

	expected := slices.Collect(maps.Keys(dataServer.Hosts))
	if len(expected) == 0 {
		return nil, fmt.Errorf("name the hosts of %s first; integrity needs to know which hosts to expect", dataServer.Name)
	}

	return expected, nil
}

// RunLocal runs one pipeline step on a run on this machine.
func RunLocal(recording run.Run, step Step, expected []string, progress io.Writer) error {
	switch step {
	case StepProcess:
		return ingest.Process(recording, progress)
	case StepLabel:
		return evaluate.Label(recording, progress)
	case StepVerify:
		return evaluate.Verify(recording, progress)
	case StepIntegrity:
		return evaluate.Check(recording, expected, progress)
	default:
		return fmt.Errorf("unknown step %q", step)
	}
}
