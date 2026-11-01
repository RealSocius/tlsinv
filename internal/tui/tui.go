// Package tui is the terminal front end of tlsinv. It only displays and
// dispatches; everything it does goes through package kit.
package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RealSocius/tlsinv/kit"
)

type tab int

const (
	tabServers tab = iota
	tabInventory
	tabLive
)

var tabNames = []string{"Servers", "Inventory", "Live"}

type model struct {
	cfg           *kit.Config
	width, height int
	tab           tab
	servers       serversView
	inventory     inventoryView
	live          liveView
	details       *detailsView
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
	cfg, err := kit.LoadConfig()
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
	return tea.Batch(m.sp.Tick, m.loadRuns(), m.loadInventory(), m.pollLive(), liveTickCmd(m.live.gen))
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
		m.servers.clampRun()
		return m, nil
	case inventoryMsg:
		m.inventory.load(msg)
		return m, nil
	case handshakesMsg:
		if m.details != nil {
			m.details.rows, m.details.err = msg.rows, msg.err
		}
		return m, nil
	case talksMsg:
		if m.details != nil {
			m.details.talks, m.details.talksErr = &msg.talks, msg.err
		}
		return m, nil
	case liveTickMsg:
		if !m.inventory.live || msg.gen != m.inventory.liveGen {
			return m, nil
		}
		return m, tea.Batch(m.loadInventory(), liveTick(msg.gen))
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
			m.live.add(msg)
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
	case m.details != nil:
		if msg.String() == "esc" || msg.String() == "q" {
			m.details = nil
		} else {
			m.details.key(msg.String())
		}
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
	case m.details != nil:
		body = m.details.view(m.width, bodyHeight)
	case m.tab == tabServers:
		body = m.servers.view(m, m.width, bodyHeight)
	case m.tab == tabLive:
		body = m.renderLive(m.width, bodyHeight)
	default:
		body = m.inventory.render(m.cfg.Servers, m.width, bodyHeight)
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
	case m.details != nil:
		return "↑/↓ scroll · esc back"
	case m.tab == tabServers:
		return "↑/↓ server · ←/→ pane · n new · d delete · p/l/v/i step · a all steps · o output · tab next · ? help · q quit"
	case m.tab == tabLive:
		return "←/→ pane · ↑/↓ select · space pause · c clear · tab next · ? help · q quit"
	default:
		return "↑/↓ move · enter open · space fold · / filter · r name host · L re-read every minute · R reload · tab next · ? help · q quit"
	}
}

const helpText = `tlsinv

Servers   where you capture. A local server is a runs directory on this
          machine, for example the lab's data/runs. Its runs are listed on
          the right with the pipeline steps each one has gone through:

            process    pcaps -> fingerprints (Zeek + JA4)
            label      which process made each handshake (lab runs)
            verify     every JA4 recomputed by a second implementation
            integrity  checksums intact, every expected host seen

Inventory what runs where: server -> host -> service. A service is one JA4
          fingerprint until the resolver exists. Name hosts with r; the
          names are kept in the config and shown everywhere.

Live      handshakes seconds after they happen, from every run that is
          recording: who talks to whom in the last minute, and a feed. It
          reads the sensors' live Zeek every 5 seconds; it is for watching,
          the evaluation still comes from the sealed pcaps.

          In Inventory, L re-reads the processed data every minute; that
          depends on the sensor's rotation interval (default 5 minutes).

Any key closes this help.`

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
