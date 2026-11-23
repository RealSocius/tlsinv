package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const frameHeight = 5

var helpText = fmt.Sprintf(`tlsinv

Servers    where you capture, and their runs with the steps each went through:
           process (pcaps -> fingerprints), label (which process, lab only),
           verify (second JA4 implementation), integrity (all hosts seen).

Inventory  hosts | their connections | detail. A host's connections start
           with who calls it, then its own calls grouped by class.
           r names a host, / filters, L turns live off and on: live
           connections plus a sync every rotation.

Live       every recording run, seconds behind: sources | calls | detail.
           Hosts making the same calls fold into one fleet. Counts are the
           last minute; space pauses, c clears.

Map        who calls whom: internal hosts as fan-ins, external destinations
           by class. s switches between live and processed data.

Classes    the opinion on what matters, most important first:
           new > dependency > unknown-external > registry > code-hosting
           > os-updates. "new" is a connection first seen in the last %.0f h,
           once there is older data. Rules and order are set under classify:
           and priority: in the config.

←/→ or 1/2/3 move between panes, ↑/↓ select. Any key closes this help.`, topology.NewWindow.Hours())

// View draws the frame: header, the body of the open overlay or tab,
// status line and key hints.
func (model Model) View() tea.View {
	var screen strings.Builder
	screen.WriteString(model.header() + "\n\n")

	bodyHeight := model.height - frameHeight
	screen.WriteString(draw.Fit(model.body(bodyHeight), bodyHeight) + "\n")
	screen.WriteString(model.statusLine.View(model.width) + "\n")
	screen.WriteString(draw.Dim.Render(draw.Truncate(model.hints(), model.width)))

	view := tea.NewView(screen.String())
	view.AltScreen = true
	view.WindowTitle = "tlsinv"

	return view
}

// body is the open overlay, else the active tab.
func (model Model) body(height int) string {
	switch {
	case model.showingHelp:
		return helpText
	case model.showingOutput:
		return draw.Box.Render(strings.TrimRight(model.lastOutput, "\n"))
	case model.newServer != nil:
		return model.newServer.View()
	case model.hostName != nil:
		return model.hostName.View()
	case model.activeTab == tabServers:
		return model.servers.View(model.width, height, model.config.Servers)
	case model.activeTab == tabLive:
		return model.live.View(model.width, height, model.config.Classes())
	case model.activeTab == tabMap:
		return model.trafficMap.View(model.width, height, model.config.Classes(), model.live.Edges(), model.inventory.ProcessedEdges())
	}

	return model.inventory.View(model.width, height, model.config, model.live.Edges())
}

// header is the title and tab bar, with the live marker on the right.
func (model Model) header() string {
	tabs := make([]string, 0, len(tabNames))
	for i, name := range tabNames {
		if tab(i) == model.activeTab {
			tabs = append(tabs, draw.TabActive.Render(name))
		} else {
			tabs = append(tabs, draw.Tab.Render(name))
		}
	}

	left := draw.Title.Render("tlsinv") + "  " + strings.Join(tabs, "  ")
	right := ""
	if model.inventory.Live() {
		right = draw.OK.Render("● live")
	}
	gap := max(1, model.width-lipgloss.Width(left)-lipgloss.Width(right))

	return left + strings.Repeat(" ", gap) + right
}

func (model Model) hints() string {
	switch {
	case model.newServer != nil:
		return "tab next field · enter save · esc cancel"
	case model.hostName != nil:
		return "enter save (empty removes the name) · esc cancel"
	case model.showingHelp || model.showingOutput:
		return "any key closes"
	case model.activeTab == tabServers:
		return "↑/↓ server · ←/→ pane · p/l/v/i/a steps · ssh: t test D deploy s start x stop y sync · n new · d delete · o output · ? help"
	case model.activeTab == tabMap:
		return "s live/processed · ↑/↓ scroll · tab next · ? help · q quit"
	case model.activeTab == tabLive:
		return "←/→ pane · ↑/↓ select · space pause · c clear · tab next · ? help · q quit"
	default:
		return "←/→ pane · ↑/↓ select · / filter · r name host · L live on/off · R reload · tab next · ? help · q quit"
	}
}
