package livetab

import (
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

// Key handles a key on the Live tab.
//
// Keys:
//   - space: pause and resume polling; c: clear what was collected.
//   - ←/→, 1/2/3, ↑/↓: move between panes and rows.
func (tab Tab) Key(key string) Tab {
	switch key {
	case "space", " ":
		tab.paused = !tab.paused
	case "c":
		tab.edges, tab.selectedSource, tab.selectedEdge = topology.NewLiveEdges(liveWindow), 0, 0
	case "left", "h", "esc", "right", "l", "enter", "1", "2", "3":
		tab.focusedPane = component.PaneAfterKey(tab.focusedPane, key)
	case "up", "k", "down", "j":
		tab.moveSelection(component.CursorStep(key))
	}

	return tab
}

func (tab *Tab) moveSelection(by int) {
	switch tab.focusedPane {
	case component.ListPane:
		tab.selectedSource = max(0, tab.selectedSource+by)
		tab.selectedEdge = 0
	case component.ItemPane:
		tab.selectedEdge = max(0, tab.selectedEdge+by)
	}
}
