// Package dataset loads a run's handshakes as observations, folds repeats
// and divides them into the parts of a split.
package dataset

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed labelled.sql
var labelledQuery string

// Load reads the labelled handshakes of a run and labels each at the given level.
//
// Levels:
//   - program: the process name.
//   - stack: the process name mapped through the stacks file, per host
//     release from meta.json (wget is OpenSSL on Ubuntu 24.04, GnuTLS on 26.04).
func Load(runDirectory, stacksFile, level string) ([]model.Observation, error) {
	var handshakes []labelledHandshake
	labelledFiles := []duckdb.Variable{
		{Name: "ssl", Value: run.SSL},
		{Name: "labelled", Value: run.Labelled},
	}
	if err := duckdb.JSON(runDirectory, duckdb.Script(labelledFiles, labelledQuery), &handshakes); err != nil {
		return nil, fmt.Errorf("%s: %w (run 'tlsinv process' and 'tlsinv label' first)", runDirectory, err)
	}

	var stacks map[string]string
	switch level {
	case model.LevelProgram:
	case model.LevelStack:
		var err error
		if stacks, err = readStacks(stacksFile); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("label level %q: use program or stack", level)
	}

	releaseByHost, err := hostReleases(runDirectory)
	if err != nil {
		return nil, err
	}

	observations := make([]model.Observation, 0, len(handshakes))
	for _, labelled := range handshakes {
		label, err := handshakeLabel(labelled, stacks, releaseByHost, stacksFile)
		if err != nil {
			return nil, err
		}

		observations = append(observations, labelled.observation(label))
	}

	return observations, nil
}

// handshakeLabel is the program name without a stacks file, else the
// program's stack on the host's release, else its stack on any release.
func handshakeLabel(
	labelled labelledHandshake,
	stacks, releaseByHost map[string]string,
	stacksFile string,
) (string, error) {
	if stacks == nil {
		return labelled.Program, nil
	}

	if label, ok := stacks[labelled.Program+"@"+releaseByHost[labelled.Host]]; ok {
		return label, nil
	}

	if label, ok := stacks[labelled.Program]; ok {
		return label, nil
	}

	return "", fmt.Errorf("program %q on %s (release %q) has no stack in %s", labelled.Program, labelled.Host, releaseByHost[labelled.Host], stacksFile)
}

// hostReleases maps each machine of the run's meta.json to its release; a
// run without meta.json has none.
func hostReleases(runDirectory string) (map[string]string, error) {
	var runDescription struct {
		Machines []struct{ Name, Release string }
	}
	if descriptionJSON, err := os.ReadFile(runDirectory + "/" + run.MetaFile); err == nil {
		if err := json.Unmarshal(descriptionJSON, &runDescription); err != nil {
			return nil, err
		}
	}

	releaseByHost := map[string]string{}
	for _, machine := range runDescription.Machines {
		releaseByHost[machine.Name] = machine.Release
	}

	return releaseByHost, nil
}
