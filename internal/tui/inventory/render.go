package inventory

import (
	"fmt"
	"slices"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const (
	hostNameWidth        = 16
	peerWidth            = 24
	ja4aWidth            = 11
	recentHandshakeLimit = 10
)

// View draws the header and the panes hosts | connections | detail.
func (tab Tab) View(
	width, height int,
	config *server.Config,
	liveEdges *topology.LiveEdges,
) string {
	header := tab.header(config.Servers)
	if len(config.Servers) == 0 {
		return header + "\n" + draw.Dim.Render("No servers yet. Add one on the Servers tab.")
	}

	hosts := tab.visibleHosts(config, liveEdges)
	if len(hosts) == 0 {
		return header + "\n" + draw.Dim.Render("No processed runs and no live data yet. On the Servers tab, start a capture or process a run.")
	}

	hostPane := draw.Pane{Title: "Hosts", Selected: min(tab.selectedHost, len(hosts)-1), Rows: make([]string, 0, len(hosts))}
	for _, host := range hosts {
		hostPane.Rows = append(hostPane.Rows, hostRow(host))
	}
	host := hosts[hostPane.Selected]

	items := hostItems(host)
	itemPane := draw.Pane{Title: "Connections · " + host.Name, Selected: min(tab.selectedItem, max(0, len(items)-1))}
	for _, item := range items {
		itemPane.Rows = append(itemPane.Rows, itemRow(item))
	}

	detailPane := draw.Pane{Title: "Detail", Selected: -1}
	if len(items) > 0 {
		detailPane.Rows = tab.itemDetail(items[itemPane.Selected])
	}

	return header + "\n" + draw.Panes([3]draw.Pane{hostPane, itemPane, detailPane}, tab.focusedPane, width, height-1)
}

// header is the tab title with filter, read time, per-server sync state and
// load errors.
func (tab Tab) header(configured []server.Server) string {
	header := draw.Heading.Render("INVENTORY")
	if tab.filter != "" || tab.filtering {
		header += "  filter: " + tab.filter
		if tab.filtering {
			header += "▏"
		}
	}

	if !tab.loadedAt.IsZero() {
		header += "  " + draw.Dim.Render("read "+draw.Ago(tab.loadedAt))
	}

	if tab.live {
		header += tab.syncStates(configured)
	}

	for name, err := range tab.errorsByServer {
		if err != nil {
			header += "  " + draw.Fail.Render(name+": "+err.Error())
		}
	}

	return header
}

// syncStates is each server's live sync: running, failed or when it last
// succeeded.
func (tab Tab) syncStates(configured []server.Server) string {
	var states string
	for _, listed := range configured {
		switch {
		case tab.refreshing == listed.Name:
			states += "  " + draw.Warn.Render("syncing "+listed.Name+" …")
		case tab.refreshErrors[listed.Name] != nil:
			states += "  " + draw.Fail.Render(listed.Name+" sync: "+tab.refreshErrors[listed.Name].Error())
		case !tab.refreshed[listed.Name].IsZero():
			states += "  " + draw.Dim.Render(listed.Name+" synced "+draw.Ago(tab.refreshed[listed.Name]))
		}
	}

	return states
}

// hostRow is a host with the number of its own calls and of its callers.
func hostRow(host topology.Host) string {
	return fmt.Sprintf("%s %s", draw.PadRight(host.Name, hostNameWidth), draw.Dim.Render(fmt.Sprintf("↑%d ↓%d", len(host.Out), len(host.In))))
}

func itemRow(item inventoryItem) string {
	if item.kind == itemHeading {
		return draw.Heading.Render(item.title)
	}

	arrow, peer := "→", item.edge.Target()
	if item.kind == itemIn {
		arrow, peer = "←", item.edge.FromName
	}

	return fmt.Sprintf("  %s %s %s %s",
		arrow,
		draw.PadRight(peer, peerWidth),
		draw.PadRight(draw.Dim.Render(item.edge.JA4a()), ja4aWidth),
		seenText(item.edge),
	)
}

// itemDetail is the detail pane: the connection and its recent handshakes.
func (tab Tab) itemDetail(item inventoryItem) []string {
	if item.kind == itemHeading {
		return []string{draw.Heading.Render(item.title), draw.Dim.Render("select a connection below it")}
	}

	rows := edgeDetail(item.edge)
	rows = append(rows, "", draw.Heading.Render("recent handshakes"))
	switch {
	case item.edge.Live:
		rows = append(rows, draw.Warn.Render("live, not processed yet"), draw.Dim.Render("the Live tab shows them; the processed row replaces this one after the next sync"))
	case tab.recentEdgeKey != item.edge.HandshakeKey():
		rows = append(rows, draw.Dim.Render("loading …"))
	case tab.recentError != nil:
		rows = append(rows, draw.Fail.Render(tab.recentError.Error()))
	default:
		for _, handshake := range tab.recentHandshakes[:min(recentHandshakeLimit, len(tab.recentHandshakes))] {
			rows = append(rows, fmt.Sprintf("%s  %s", handshake.Time.Format("01-02 15:04:05"), draw.Dim.Render(handshake.Run)))
		}
	}

	return rows
}

func edgeDetail(edge topology.Edge) []string {
	process := draw.Dim.Render("unknown (only lab runs have an oracle)")
	switch {
	case len(edge.Processes) > 1:
		process = draw.Warn.Render(describeProcesses(edge.Processes)) + draw.Dim.Render(" · shared fingerprint")
	case len(edge.Processes) == 1:
		process = draw.OK.Render(describeProcesses(edge.Processes))
	}

	rows := slices.Concat(
		[]string{
			draw.Heading.Render(edge.FromName + " → " + edge.Target()),
			component.ScopeRow(edge),
			"",
			"process      " + process,
		},
		component.ConnectionRows(edge),
		[]string{fmt.Sprintf("seen         %d× · %s – %s", edge.Handshakes, edge.First.Format("01-02 15:04"), edge.Last.Format("01-02 15:04"))},
	)
	if edge.New {
		rows = append(rows, draw.Warn.Render("new: first seen "+draw.Ago(edge.First)))
	}

	return rows
}

// seenText is how often an edge was seen; a live edge says so instead.
func seenText(edge topology.Edge) string {
	if edge.Live {
		return draw.Warn.Render(fmt.Sprintf("live %d×", edge.Handshakes))
	}

	return draw.Dim.Render(fmt.Sprintf("%d×", edge.Handshakes))
}

func describeProcesses(labels []string) string {
	described := make([]string, len(labels))
	for i, label := range labels {
		described[i] = topology.DescribeProcess(label)
	}

	return strings.Join(described, ", ")
}
