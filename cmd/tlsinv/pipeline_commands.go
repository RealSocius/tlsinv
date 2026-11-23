package main

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/run"
)

// pipelineStepCommand runs 'tlsinv process|label|verify|integrity <run>' on
// this host; process with no completed pcap yet prints why and succeeds.
//
// Arguments:
//   - [0]: the step name.
//   - [1]: the run; any after it go to the step.
//   - --rebuild (process only, right after the step): keep the old derived/
//     aside and build a new one.
func pipelineStepCommand(arguments []string) error {
	rebuild := arguments[0] == "process" && len(arguments) > 1 && arguments[1] == "--rebuild"
	if rebuild {
		arguments = slices.Delete(arguments, 1, 2)
	}
	if len(arguments) < 2 {
		return fmt.Errorf("usage: tlsinv %s <run>", arguments[0])
	}

	stepRun, err := run.Resolve(arguments[1])
	if err != nil {
		return err
	}

	if rebuild {
		keptDirectory, err := stepRun.MoveDerivedAside()
		if err != nil {
			return err
		}

		fmt.Println("kept the previous derived/ as", keptDirectory)
	}

	step := pipeline.Step(arguments[0])
	err = pipeline.RunLocal(stepRun, step, arguments[2:], os.Stdout)
	if step == pipeline.StepProcess && errors.Is(err, ingest.ErrNothingCompleted) {
		fmt.Println(err)
		return nil
	}

	return err
}
