package servers

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/run"
)

var stepKeys = map[string]pipeline.Step{
	"p": pipeline.StepProcess,
	"l": pipeline.StepLabel,
	"v": pipeline.StepVerify,
	"i": pipeline.StepIntegrity,
}

// stepsRequest runs pipeline steps on one run off the UI loop.
type stepsRequest struct {
	config    *server.Config
	selected  *server.Server
	recording run.Run
	steps     []pipeline.Step
}

// runSteps runs pipeline steps in order on the selected run and stops at the
// first that fails.
func (tab Tab) runSteps(steps []pipeline.Step, config *server.Config, statusLine *component.StatusLine) tea.Cmd {
	selected := tab.selectedServer(config.Servers)
	if selected == nil || len(tab.runs) == 0 {
		statusLine.ReportError("select a server with runs first")
		return nil
	}

	recording := tab.runs[tab.selectedRun].Run
	stepNames := make([]string, 0, len(steps))
	for _, step := range steps {
		stepNames = append(stepNames, string(step))
	}

	request := stepsRequest{config: config, selected: selected, recording: recording, steps: steps}

	return statusLine.Start(strings.Join(stepNames, " + ")+" "+recording.ID(), request.run)
}

func (request stepsRequest) run() tea.Msg {
	var transcript strings.Builder
	var summaries []string
	for _, step := range request.steps {
		stepOutput, err := pipeline.RunStep(request.config, request.selected, request.recording, step)
		fmt.Fprintf(&transcript, "── %s\n%s", step, stepOutput)
		if err != nil {
			return request.failed(step, transcript.String(), fmt.Errorf("%w (o shows the output)", err))
		}

		summary, err := pipeline.Summary(request.recording, step)
		if err != nil {
			return request.failed(step, transcript.String(), err)
		}
		summaries = append(summaries, string(step)+": "+summary)
	}

	return component.OperationDoneMsg{
		Label:         request.recording.ID(),
		CommandOutput: transcript.String(),
		Summary:       strings.Join(summaries, " │ "),
		Reload:        true,
	}
}

func (request stepsRequest) failed(step pipeline.Step, transcript string, err error) component.OperationDoneMsg {
	return component.OperationDoneMsg{
		Label:         string(step) + " " + request.recording.ID(),
		CommandOutput: transcript,
		Err:           err,
		Reload:        true,
	}
}
