package inventory

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

// Key handles a key on the Inventory tab.
//
// Keys:
//   - ←/→, 1/2/3, ↑/↓: move between panes and rows.
//   - /: filter hosts; r: name the selected host.
//   - L: live on and off; R: reload the processed edges.
func (tab Tab) Key(
	key string,
	config *server.Config,
	liveEdges *topology.LiveEdges,
	statusLine *component.StatusLine,
) (Tab, tea.Cmd, Request) {
	hosts := tab.visibleHosts(config, liveEdges)
	switch key {
	case "left", "h", "esc":
		tab.focusedPane = component.PaneAfterKey(tab.focusedPane, key)
		return tab, nil, Request{}
	case "right", "l", "enter", "1", "2", "3":
		tab.focusedPane = component.PaneAfterKey(tab.focusedPane, key)
		return tab, tab.loadRecentHandshakes(config, hosts), Request{}
	case "up", "k", "down", "j":
		tab.moveCursor(component.CursorStep(key), hosts)
		return tab, tab.loadRecentHandshakes(config, hosts), Request{}
	case "/":
		tab.filtering = true
	case "r":
		if len(hosts) > 0 {
			return tab, nil, Request{HostToName: &hosts[min(tab.selectedHost, len(hosts)-1)]}
		}
	case "L":
		toggled, command := tab.toggleLive(config, statusLine)
		return toggled, command, Request{}
	case "R":
		return tab, Load(config.Classes(), config.Servers), Request{}
	}

	return tab, nil, Request{}
}

// moveCursor moves through the hosts or the connections of the selected
// host, whichever pane is focused.
func (tab *Tab) moveCursor(by int, hosts []topology.Host) {
	switch tab.focusedPane {
	case component.ListPane:
		tab.selectedHost = max(0, min(len(hosts)-1, tab.selectedHost+by))
		tab.selectedItem = 0
		tab.selectedItem = tab.nextItem(0, hosts)
	case component.ItemPane:
		tab.selectedItem = tab.nextItem(by, hosts)
	}
}

// nextItem moves the cursor by one connection, stepping over the headings;
// by 0 snaps forward to the nearest connection.
func (tab Tab) nextItem(by int, hosts []topology.Host) int {
	host, _, ok := tab.selection(hosts)
	if !ok {
		return 0
	}

	items := hostItems(host)
	step := by
	if by == 0 {
		if tab.selectedItem < len(items) && items[tab.selectedItem].kind != itemHeading {
			return tab.selectedItem
		}
		step = 1
	}

	index := tab.selectedItem
	for range items {
		next := index + step
		if next < 0 || next >= len(items) {
			return index
		}
		index = next
		if items[index].kind != itemHeading {
			return index
		}
	}

	return index
}

// FilterKey edits the host filter while / is active.
func (tab Tab) FilterKey(keyPress tea.KeyPressMsg) Tab {
	switch keyPress.String() {
	case "enter", "esc":
		tab.filtering = false
		if keyPress.String() == "esc" {
			tab.filter = ""
		}
	case "backspace":
		if runes := []rune(tab.filter); len(runes) > 0 {
			tab.filter = string(runes[:len(runes)-1])
		}
	default:
		if typed := keyPress.Key().Text; typed != "" {
			tab.filter += typed
		}
	}

	tab.selectedHost, tab.selectedItem = 0, 0

	return tab
}
