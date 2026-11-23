package servers

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
)

type RunsMsg struct {
	Runs []pipeline.RunStatus
	Err  error
}

// runsRequest lists the runs of one server off the UI loop.
type runsRequest struct{ selected *server.Server }

// LoadRuns lists the runs of the selected server.
func (tab Tab) LoadRuns(configured []server.Server) tea.Cmd {
	selected := tab.selectedServer(configured)
	if selected == nil {
		return nil
	}

	return runsRequest{selected}.load
}

func (request runsRequest) load() tea.Msg {
	runs, err := pipeline.Runs(request.selected)

	return RunsMsg{runs, err}
}

func (tab Tab) RunsLoaded(message RunsMsg) Tab {
	tab.runs, tab.runsError = message.Runs, message.Err
	tab.selectedRun = max(0, min(tab.selectedRun, len(tab.runs)-1))

	return tab
}
