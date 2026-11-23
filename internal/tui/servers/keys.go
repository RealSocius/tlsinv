package servers

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

// Key handles a key on the Servers tab.
//
// Keys:
//   - ↑/↓, ←/→: move through servers or runs, switch between the two.
//   - t D s x y: ssh control commands, see serverActions.
//   - p l v i, a: one pipeline step or all of them on the selected run.
//   - n, d: add a server, remove one (d twice).
func (tab Tab) Key(key string, config *server.Config, statusLine *component.StatusLine) (Tab, tea.Cmd, Request) {
	if key != "d" {
		tab.confirmingDelete = false
	}

	switch key {
	case "up", "k", "down", "j":
		moved, command := tab.moveCursor(component.CursorStep(key), config.Servers, statusLine)
		return moved, command, Request{}
	case "right":
		tab.runsPaneFocused = len(tab.runs) > 0
		tab.explainRun(statusLine)
		return tab, nil, Request{}
	case "left":
		tab.runsPaneFocused = false
		return tab, nil, Request{}
	case "n":
		return tab, nil, Request{OpenServerForm: true}
	case "d":
		return tab.deleteServer(config, statusLine)
	case "a":
		return tab, tab.runSteps(pipeline.Steps, config, statusLine), Request{}
	}

	if action, ok := serverActions[key]; ok {
		return tab, tab.serverAction(action, config, statusLine), Request{}
	}

	if step, ok := stepKeys[key]; ok {
		return tab, tab.runSteps([]pipeline.Step{step}, config, statusLine), Request{}
	}

	return tab, nil, Request{}
}

// moveCursor moves through the runs when their pane is focused, else
// through the servers, and then lists the runs of the new server.
func (tab Tab) moveCursor(by int, configured []server.Server, statusLine *component.StatusLine) (Tab, tea.Cmd) {
	if tab.runsPaneFocused {
		tab.selectedRun = component.StepCursor(tab.selectedRun, by, len(tab.runs))
		tab.explainRun(statusLine)
		return tab, nil
	}

	tab.selected = component.StepCursor(tab.selected, by, len(configured))
	tab.selectedRun = 0

	return tab, tab.LoadRuns(configured)
}

// deleteServer asks for confirmation on the first d and removes the selected
// server from the config on the second.
func (tab Tab) deleteServer(config *server.Config, statusLine *component.StatusLine) (Tab, tea.Cmd, Request) {
	selected := tab.selectedServer(config.Servers)
	if selected == nil {
		return tab, nil, Request{}
	}

	if !tab.confirmingDelete {
		tab.confirmingDelete = true
		statusLine.Report("press d again to remove " + selected.Name + " from the config (its runs stay on disk)")
		return tab, nil, Request{}
	}

	name := selected.Name
	config.Servers = append(config.Servers[:tab.selected], config.Servers[tab.selected+1:]...)
	tab.selected, tab.confirmingDelete = max(0, tab.selected-1), false
	if err := config.Save(); err != nil {
		statusLine.ReportError("✗ save config: " + err.Error())
		return tab, nil, Request{RemovedServer: name}
	}

	statusLine.Report("✓ removed " + name)

	return tab, nil, Request{RemovedServer: name, Reload: true}
}

// explainRun puts what the user must know about the selected run into the
// status line: why it was aborted, or that it is still being written.
func (tab Tab) explainRun(statusLine *component.StatusLine) {
	if len(tab.runs) == 0 {
		return
	}

	switch selected := tab.runs[tab.selectedRun]; selected.State {
	case pipeline.StateAborted:
		statusLine.ReportError("aborted: " + selected.Aborted)
	case pipeline.StateRecording:
		statusLine.Report("still recording: steps use only the completed pcaps; watch it on the Live tab")
	default:
		statusLine.Report("")
	}
}
