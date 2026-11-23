package servers

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const (
	serverListWidth = 34
	serverNameWidth = 14
)

// The columns of a run row before its step marks.
//
// Columns:
//   - runIndent: the selection marker.
//   - pcapsWidth: the pcap count with its unit, "%3d pcaps   ".
const (
	runIndent    = 2
	runIDWidth   = 18
	profileWidth = 5
	stateWidth   = 13
	pcapsWidth   = 12
)

const stepColumnTitles = "process label verify integrity"

// View draws the server list on the left and the runs of the selected one
// with their step marks on the right.
func (tab Tab) View(width, height int, configured []server.Server) string {
	if len(configured) == 0 {
		return draw.Dim.Render("No servers configured. Press n to add one.\n\nA local server reads a runs directory on this machine; an ssh server\nreads one on a remote host.")
	}

	leftWidth := min(serverListWidth, width/3)

	return lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(leftWidth).Render(tab.serverList(leftWidth, configured)),
		lipgloss.NewStyle().Width(width-leftWidth).Render(tab.runList(height, configured)),
	)
}

// serverList is the left column: one row per server, the selected one marked
// and dimmed to a heading while the runs pane has the focus.
func (tab Tab) serverList(width int, configured []server.Server) string {
	var list strings.Builder
	list.WriteString(draw.Heading.Render("SERVERS") + "\n")
	for i, listed := range configured {
		row := serverRow(listed, width-2)
		switch {
		case i != tab.selected:
			row = "  " + row
		case tab.runsPaneFocused:
			row = draw.Heading.Render("▸ " + row)
		default:
			row = draw.Selected.Render("▸ " + row)
		}
		list.WriteString(row + "\n")
	}

	return list.String()
}

func serverRow(configured server.Server, width int) string {
	connection := configured.Connection.Type
	if configured.Connection.Target != "" {
		connection += " " + configured.Connection.Target
	}

	return draw.Truncate(fmt.Sprintf("%-*s %s", serverNameWidth, configured.Name, connection), width)
}

// runList is the right column: the runs of the selected server with their
// step marks, as many as fit height.
func (tab Tab) runList(height int, configured []server.Server) string {
	var list strings.Builder
	list.WriteString(runsHeader() + "\n")
	switch {
	case tab.runsError != nil:
		list.WriteString(draw.Fail.Render(tab.runsError.Error()))
	case len(tab.runs) == 0:
		list.WriteString(draw.Dim.Render("no runs in " + tab.selectedServer(configured).Runs))
	default:
		for i, listed := range tab.runs {
			if i == tab.selectedRun && tab.runsPaneFocused {
				list.WriteString(draw.Selected.Render("▸ ") + runRow(listed) + "\n")
			} else {
				list.WriteString("  " + runRow(listed) + "\n")
			}
			if i >= height-3 {
				break
			}
		}
	}

	return list.String()
}

// runsHeader titles the step marks, "process" ending just before the first.
func runsHeader() string {
	firstMarkColumn := runIndent + runIDWidth + 1 + profileWidth + 1 + stateWidth + 1 + pcapsWidth
	gap := firstMarkColumn - len("RUNS") - len("process")

	return draw.Heading.Render("RUNS") + strings.Repeat(" ", gap) + draw.Dim.Render(stepColumnTitles)
}

func runRow(listed pipeline.RunStatus) string {
	return fmt.Sprintf("%-*s %-*s %s %3d pcaps   %s       %s     %s        %s",
		runIDWidth,
		listed.ID(),
		profileWidth,
		listed.Profile(),
		draw.PadRight(stateText(listed.State), stateWidth),
		listed.Pcaps,
		stepMark(listed.Done[pipeline.StepProcess]),
		stepMark(listed.Done[pipeline.StepLabel]),
		stepMark(listed.Done[pipeline.StepVerify]),
		stepMark(listed.Done[pipeline.StepIntegrity]),
	)
}

func stateText(state pipeline.RunState) string {
	switch state {
	case pipeline.StateRecording:
		return draw.OK.Render("● recording")
	case pipeline.StateAborted:
		return draw.Fail.Render("✗ aborted")
	default:
		return draw.Dim.Render("sealed")
	}
}

func stepMark(done bool) string {
	if done {
		return draw.OK.Render("✓")
	}

	return draw.Dim.Render("·")
}
