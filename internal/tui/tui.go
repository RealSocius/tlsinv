// Package tui is the terminal front end of tlsinv. It only displays and
// dispatches; the work happens in the other internal packages.
package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RealSocius/tlsinv/internal/server"
)

type tab int

const (
	tabServers tab = iota
	tabInventory
	tabLive
	tabMap
)

var tabNames = []string{"Servers", "Inventory", "Live", "Map"}

type model struct {
	cfg           *server.Config
	width, height int
	tab           tab
	servers       serversView
	inventory     inventoryView
	live          liveView
	mapv          mapView
	form          *serverForm
	rename        *renameForm
	help          bool
	sp            spinner.Model
	busy          string
	status        string
	statusErr     bool
	output        string
	showOutput    bool
}

// Run starts the terminal UI and returns when the user quits.
func Run() error {
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	m := model{cfg: cfg, sp: sp, inventory: newInventoryView(), live: newLiveView()}
	if len(cfg.Servers) == 0 {
		m.status = "no servers yet: press n to add one (config: " + cfg.Path() + ")"
	}
	_, err = tea.NewProgram(m).Run()
	return err
}

func (m model) Init() tea.Cmd {
	_, refresh := m.refreshDue()
	return tea.Batch(m.sp.Tick, m.loadRuns(), m.loadInventory(), m.pollLive(), liveTickCmd(m.live.gen),
		liveTick(m.inventory.liveGen), refresh)
}

type doneMsg struct {
	label   string
	output  string
	summary string
	err     error
	reload  bool
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.sp, cmd = m.sp.Update(msg)
		return m, cmd
	case doneMsg:
		m.busy = ""
		m.output = msg.output
		if msg.err != nil {
			m.status, m.statusErr = "✗ "+msg.label+": "+msg.err.Error(), true
		} else {
			m.status, m.statusErr = "✓ "+msg.label+"  "+msg.summary, false
		}
		if msg.reload {
			return m, tea.Batch(m.loadRuns(), m.loadInventory())
		}
		return m, nil
	case runsMsg:
		m.servers.runs, m.servers.runsErr = msg.runs, msg.err
		m.servers.runSel = max(0, min(m.servers.runSel, len(m.servers.runs)-1))
		return m, nil
	case inventoryMsg:
		m.inventory.edges, m.inventory.errs, m.inventory.loadedAt = msg.edges, msg.errs, time.Now()
		return m, nil
	case handshakesMsg:
		m.inventory.recent, m.inventory.recentFor, m.inventory.recentErr = msg.rows, msg.key, msg.err
		return m, nil
	case liveTickMsg:
		if !m.inventory.live || msg.gen != m.inventory.liveGen {
			return m, nil
		}
		m, refresh := m.refreshDue()
		return m, tea.Batch(m.loadInventory(), liveTick(msg.gen), refresh)
	case refreshMsg:
		m.inventory.refreshing = ""
		m.inventory.refreshed[msg.server], m.inventory.refreshErr[msg.server] = time.Now(), msg.err
		m, refresh := m.refreshDue()
		return m, tea.Batch(m.loadInventory(), m.loadRuns(), refresh)
	case liveFeedTickMsg:
		if msg.gen != m.live.gen {
			return m, nil
		}
		if m.live.paused {
			return m, liveTickCmd(msg.gen)
		}
		return m, tea.Batch(m.pollLive(), liveTickCmd(msg.gen))
	case livePollMsg:
		if msg.gen == m.live.gen {
			m.live.err, m.live.polled = msg.err, time.Now()
			m.live.edges.Add(m.cfg.Classes(), msg.events, m.live.polled)
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	if m.form != nil {
		return m.form.update(m, msg)
	}
	if m.rename != nil {
		return m.rename.update(m, msg)
	}
	return m, nil
}

func (m model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch {
	case m.form != nil:
		return m.form.update(m, msg)
	case m.rename != nil:
		return m.rename.update(m, msg)
	case m.help:
		m.help = false
		return m, nil
	case m.showOutput:
		m.showOutput = false
		return m, nil
	case m.tab == tabInventory && m.inventory.filtering:
		return m.inventory.filterKey(m, msg)
	}
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
		return m, nil
	case "o":
		m.showOutput = m.output != ""
		return m, nil
	case "tab":
		m.tab = (m.tab + 1) % tab(len(tabNames))
		return m, nil
	case "shift+tab":
		m.tab = (m.tab + tab(len(tabNames)) - 1) % tab(len(tabNames))
		return m, nil
	}
	switch m.tab {
	case tabServers:
		return m.servers.key(m, msg.String())
	case tabLive:
		return m.live.key(m, msg.String())
	case tabMap:
		return m.mapv.key(m, msg.String()), nil
	}
	return m.inventory.key(m, msg.String())
}

// start marks a long operation as running and returns its command.
func (m *model) start(label string, cmd tea.Cmd) tea.Cmd {
	if m.busy != "" {
		m.status, m.statusErr = "busy with "+m.busy+", wait for it to finish", true
		return nil
	}
	m.busy = label
	return tea.Batch(cmd, m.sp.Tick)
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(m.header() + "\n\n")
	bodyHeight := m.height - 5
	var body string
	switch {
	case m.help:
		body = helpText
	case m.showOutput:
		body = styBox.Render(strings.TrimRight(m.output, "\n"))
	case m.form != nil:
		body = m.form.view()
	case m.rename != nil:
		body = m.rename.view()
	case m.tab == tabServers:
		body = m.servers.view(m, m.width, bodyHeight)
	case m.tab == tabLive:
		body = m.renderLive(m.width, bodyHeight)
	case m.tab == tabMap:
		body = m.renderMap(m.width, bodyHeight)
	default:
		body = m.renderInventory(m.width, bodyHeight)
	}
	b.WriteString(fit(body, bodyHeight) + "\n")
	b.WriteString(m.statusLine() + "\n")
	b.WriteString(styDim.Render(truncate(m.hints(), m.width)))
	v := tea.NewView(b.String())
	v.AltScreen = true
	v.WindowTitle = "tlsinv"
	return v
}

func (m model) header() string {
	var tabs []string
	for i, name := range tabNames {
		if tab(i) == m.tab {
			tabs = append(tabs, styTabActive.Render(name))
		} else {
			tabs = append(tabs, styTab.Render(name))
		}
	}
	left := styTitle.Render("tlsinv") + "  " + strings.Join(tabs, "  ")
	right := ""
	if m.inventory.live {
		right = styOK.Render("● live")
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m model) statusLine() string {
	if m.busy != "" {
		return m.sp.View() + " " + m.busy + " …"
	}
	if m.statusErr {
		return styFail.Render(truncate(m.status, m.width))
	}
	return truncate(m.status, m.width)
}

func (m model) hints() string {
	switch {
	case m.form != nil:
		return "tab next field · enter save · esc cancel"
	case m.rename != nil:
		return "enter save (empty removes the name) · esc cancel"
	case m.help || m.showOutput:
		return "any key closes"
	case m.tab == tabServers:
		return "↑/↓ server · ←/→ pane · p/l/v/i/a steps · ssh: t test D deploy s start x stop y sync · n new · d delete · o output · ? help"
	case m.tab == tabMap:
		return "s live/processed · ↑/↓ scroll · tab next · ? help · q quit"
	case m.tab == tabLive:
		return "←/→ pane · ↑/↓ select · space pause · c clear · tab next · ? help · q quit"
	default:
		return "←/→ pane · ↑/↓ select · / filter · r name host · L live on/off · R reload · tab next · ? help · q quit"
	}
}

const helpText = `tlsinv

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
           > os-updates. "new" is a connection first seen in the last 24 h,
           once there is older data. Rules and order are set under classify:
           and priority: in the config.

←/→ or 1/2/3 move between panes, ↑/↓ select. Any key closes this help.`

func fit(s string, height int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > height && height > 0 {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, width int) string {
	if width <= 1 || lipgloss.Width(s) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > width-1 {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func padRight(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return truncate(s, width)
}
