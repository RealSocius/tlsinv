package livetab

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const (
	sourceNameWidth = 22
	classWidth      = 16
	targetWidth     = 24
	ja4aWidth       = 11
)

// View draws the header and the panes sources | calls | detail.
func (tab Tab) View(width, height int, classes topology.Classes) string {
	sources := topology.Sources(tab.edges.Edges(classes, time.Now()))
	header := tab.header(sources)
	if len(sources) == 0 {
		return header + "\n" + draw.Dim.Render("\nNo live data. Live data comes from runs that are recording: start a capture\n(tlsinv capture start) and traffic appears here within seconds.")
	}

	selectedSource := min(tab.selectedSource, len(sources)-1)
	sourcePane := draw.Pane{Title: "Sources", Selected: selectedSource}
	for _, listed := range sources {
		sourcePane.Rows = append(sourcePane.Rows, sourceRow(listed))
	}

	source := sources[selectedSource]
	selectedEdge := min(tab.selectedEdge, len(source.Edges)-1)
	callPane := draw.Pane{Title: "Calls · " + source.Name, Selected: selectedEdge}
	for _, edge := range source.Edges {
		callPane.Rows = append(callPane.Rows, callRow(edge))
	}

	detailPane := draw.Pane{Title: "Detail", Selected: -1, Rows: liveDetail(source, source.Edges[selectedEdge], width)}

	return header + "\n" + draw.Panes([3]draw.Pane{sourcePane, callPane, detailPane}, tab.focusedPane, width, height-1)
}

// sourceRow is a source with its handshakes of the last minute, dimmed when
// it had none.
func sourceRow(source topology.Source) string {
	row := fmt.Sprintf("%s %s", draw.PadRight(source.Name, sourceNameWidth), draw.Dim.Render(fmt.Sprintf("%5d", source.InWindow)))
	if source.InWindow == 0 {
		return draw.Dim.Render(row)
	}

	return row
}

// callRow is one call of a source, dimmed when it had no handshake in the
// last minute.
func callRow(edge topology.LiveEdge) string {
	row := fmt.Sprintf("%s %s %s %s",
		draw.PadRight(edge.ShownClass(), classWidth),
		draw.PadRight(edge.Target(), targetWidth),
		draw.PadRight(edge.JA4a(), ja4aWidth),
		fmt.Sprintf("%4d", edge.InWindow),
	)
	if edge.InWindow == 0 {
		return draw.Dim.Render(row)
	}

	return row
}

// header is the feed state, the handshakes of the last minute, the poll time
// and the last poll error.
func (tab Tab) header(sources []topology.Source) string {
	total := 0
	for _, source := range sources {
		total += source.InWindow
	}

	state := draw.OK.Render("● live")
	if tab.paused {
		state = draw.Warn.Render("‖ paused")
	}
	header := fmt.Sprintf("%s  %s in the last minute", state, draw.Count(total, "handshake"))
	if !tab.polledAt.IsZero() {
		header += draw.Dim.Render("  · read " + draw.Ago(tab.polledAt) + ", every " + pollInterval.String() + " · c clears")
	}
	if tab.pollError != nil {
		header += "  " + draw.Fail.Render(tab.pollError.Error())
	}

	return header
}

// liveDetail is the detail pane: the call, the fleet behind the source and
// the newest events first.
func liveDetail(source topology.Source, edge topology.LiveEdge, width int) []string {
	rows := slices.Concat(
		[]string{
			draw.Heading.Render(source.Name + " → " + edge.Target()),
			component.ScopeRow(edge.Edge),
			"",
		},
		component.ConnectionRows(edge.Edge),
		[]string{
			fmt.Sprintf("last minute  %d×", edge.InWindow),
			fmt.Sprintf("since        %s, %d× · last %s", edge.First.Format("15:04:05"), edge.Handshakes, edge.Last.Format("15:04:05")),
		},
	)

	if len(source.Members) > 1 {
		rows = append(rows, "", draw.Heading.Render(fmt.Sprintf("%d hosts, same calls", len(source.Members))))
		rows = append(rows, draw.Wrap(strings.Join(source.Members, ", "), max(20, draw.PaneWidths(width)[2]-4))...)
	}

	rows = append(rows, "", draw.Heading.Render("recent"))
	for i := len(edge.Recent) - 1; i >= 0; i-- {
		event := edge.Recent[i]
		rows = append(rows, fmt.Sprintf("%s  %s:%d → :%d", event.Time.Format("15:04:05"), event.FromName, event.FromPort, event.Port))
	}

	return rows
}
