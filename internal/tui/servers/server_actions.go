package servers

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

// serverAction is the ssh control command of one key; run returns the
// summary for the status line and writes what it printed to the transcript.
type serverAction struct {
	name string
	run  func(request serverActionRequest, transcript *strings.Builder) (string, error)
}

// serverActionRequest runs one serverAction against a server off the UI loop.
type serverActionRequest struct {
	config   *server.Config
	selected *server.Server
	action   serverAction
	label    string
}

// serverActions by key.
//
// Keys:
//   - t: check that tlsinv can reach, run and record there.
//   - D: install the Linux binary and the sensor image.
//   - s, x: start and stop the sensor.
//   - y: process new pcaps and copy the results into the local cache.
var serverActions = map[string]serverAction{
	"t": {name: "test", run: serverActionRequest.test},
	"D": {name: "deploy", run: serverActionRequest.deploy},
	"s": {name: "start", run: serverActionRequest.start},
	"x": {name: "stop", run: serverActionRequest.stop},
	"y": {name: "sync", run: serverActionRequest.sync},
}

// serverAction runs a control command against the selected ssh server.
func (tab Tab) serverAction(action serverAction, config *server.Config, statusLine *component.StatusLine) tea.Cmd {
	selected := tab.selectedServer(config.Servers)
	if selected == nil {
		return nil
	}

	if selected.Connection.Type != server.ConnectionSSH {
		statusLine.ReportError(selected.Name + " is local: test, deploy, start, stop and sync are for ssh servers")
		return nil
	}

	request := serverActionRequest{config: config, selected: selected, action: action, label: action.name + " " + selected.Name}

	return statusLine.Start(request.label, request.run)
}

func (request serverActionRequest) run() tea.Msg {
	var transcript strings.Builder
	summary, err := request.action.run(request, &transcript)

	return component.OperationDoneMsg{
		Label:         request.label,
		CommandOutput: transcript.String(),
		Summary:       summary,
		Err:           err,
		Reload:        true,
	}
}

func (request serverActionRequest) test(transcript *strings.Builder) (string, error) {
	checks, err := server.Test(request.selected)
	failed := server.PrintChecks(transcript, checks)
	summary := fmt.Sprintf("%d of %d checks ok (o shows them)", len(checks)-failed, len(checks))
	if err == nil && failed > 0 {
		err = fmt.Errorf("%d checks failed (o shows them)", failed)
	}

	return summary, err
}

func (request serverActionRequest) deploy(transcript *strings.Builder) (string, error) {
	binary, err := server.LinuxBinary()
	if err != nil {
		return "deployed", err
	}

	return "deployed", server.Deploy(request.selected, binary, transcript)
}

func (request serverActionRequest) start(*strings.Builder) (string, error) {
	return server.Start(request.selected)
}

func (request serverActionRequest) stop(*strings.Builder) (string, error) {
	return "sensor stopped", server.Stop(request.selected)
}

func (request serverActionRequest) sync(transcript *strings.Builder) (string, error) {
	err := server.Sync(request.config, request.selected, transcript)

	return server.LastLine(transcript.String()), err
}
