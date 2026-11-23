// Package servers is the Servers tab, the configured servers and their runs,
// and the forms that change the config.
package servers

import (
	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
)

// Tab is the Servers tab: the configured servers and the runs of the
// selected one.
//
// Fields:
//   - selected, selectedRun: cursor in the server list and the run list.
//   - runsPaneFocused: ↑/↓ move through runs instead of servers.
//   - confirmingDelete: d was pressed once; the next d removes the server.
type Tab struct {
	selected         int
	selectedRun      int
	runsPaneFocused  bool
	runs             []pipeline.RunStatus
	runsError        error
	confirmingDelete bool
}

// Request is what a key on the tab asks of the root model.
//
// Fields:
//   - OpenServerForm: n was pressed.
//   - RemovedServer: the server d took out of the config; its live reader goes too.
//   - Reload: the config was saved, so runs and inventory are read again.
type Request struct {
	OpenServerForm bool
	RemovedServer  string
	Reload         bool
}

func (tab Tab) SelectServer(index int) Tab {
	tab.selected = index

	return tab
}

func (tab Tab) selectedServer(configured []server.Server) *server.Server {
	if len(configured) == 0 {
		return nil
	}

	return &configured[min(tab.selected, len(configured)-1)]
}
