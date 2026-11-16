package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/live"
	"github.com/RealSocius/tlsinv/internal/topology"
)

const (
	livePoll   = 5 * time.Second
	liveWindow = time.Minute
)

type liveView struct {
	focus   int
	source  int
	edge    int
	readers map[string]*live.Reader
	edges   *topology.LiveEdges
	err     error
	polled  time.Time
	gen     int
	paused  bool
}

type livePollMsg struct {
	gen    int
	events []topology.LiveEvent
	err    error
}

type liveFeedTickMsg struct{ gen int }

func newLiveView() liveView {
	return liveView{readers: map[string]*live.Reader{}, edges: topology.NewLiveEdges(liveWindow)}
}

func (m model) pollLive() tea.Cmd {
	gen := m.live.gen
	var readers []*live.Reader
	for i := range m.cfg.Servers {
		s := &m.cfg.Servers[i]
		r, ok := m.live.readers[s.Name]
		if !ok {
			r = live.NewReader(s)
			m.live.readers[s.Name] = r
		}
		readers = append(readers, r)
	}
	return func() tea.Msg {
		var all []topology.LiveEvent
		var errs []string
		for _, r := range readers {
			events, err := r.Poll()
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			all = append(all, events...)
		}
		var err error
		if len(errs) > 0 {
			err = fmt.Errorf("%s", strings.Join(errs, "; "))
		}
		return livePollMsg{gen: gen, events: all, err: err}
	}
}

func liveTickCmd(gen int) tea.Cmd {
	return tea.Tick(livePoll, func(time.Time) tea.Msg { return liveFeedTickMsg{gen} })
}

func (v *liveView) add(classes topology.Classes, msg livePollMsg) {
	v.err, v.polled = msg.err, time.Now()
	v.edges.Add(classes, msg.events, v.polled)
}

func (v liveView) key(m model, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "space", " ":
		m.live.paused = !m.live.paused
	case "c":
		m.live.edges, m.live.source, m.live.edge = topology.NewLiveEdges(liveWindow), 0, 0
	case "left", "h", "esc":
		m.live.focus = max(0, m.live.focus-1)
	case "right", "l", "enter":
		m.live.focus = min(2, m.live.focus+1)
	case "1", "2", "3":
		m.live.focus = int(key[0] - '1')
	case "up", "k":
		m.live.move(-1)
	case "down", "j":
		m.live.move(1)
	}
	return m, nil
}

func (v *liveView) move(by int) {
	switch v.focus {
	case 0:
		v.source = max(0, v.source+by)
		v.edge = 0
	case 1:
		v.edge = max(0, v.edge+by)
	}
}

// liveMapEdges are the edges of the last minute, counted over it.
func (m model) liveMapEdges() []topology.Edge {
	var edges []topology.Edge
	for _, e := range m.live.edges.Edges(m.cfg.Classes(), time.Now()) {
		if e.InWindow > 0 {
			e.Handshakes = e.InWindow
			edges = append(edges, e.Edge)
		}
	}
	return edges
}

func (m model) renderLive(width, height int) string {
	v := m.live
	sources := topology.Sources(v.edges.Edges(m.cfg.Classes(), time.Now()))
	head := v.head(sources)
	if len(sources) == 0 {
		return head + "\n" + styDim.Render("\nNo live data. Live data comes from runs that are recording: start a capture\n(tlsinv capture start, or experiment/lab/lab.sh start) and traffic appears here within seconds.")
	}

	sel := min(v.source, len(sources)-1)
	list := pane{title: "Sources", sel: sel}
	for _, s := range sources {
		row := fmt.Sprintf("%s %s", padRight(s.Name, 22), styDim.Render(fmt.Sprintf("%5d", s.InWindow)))
		if s.InWindow == 0 {
			row = styDim.Render(row)
		}
		list.rows = append(list.rows, row)
	}

	src := sources[sel]
	esel := min(v.edge, len(src.Edges)-1)
	conns := pane{title: "Calls · " + src.Name, sel: esel}
	for _, e := range src.Edges {
		row := fmt.Sprintf("%s %s %s %s", padRight(e.ClassOf(), 16), padRight(e.Target(), 24),
			padRight(e.JA4a(), 11), fmt.Sprintf("%4d", e.InWindow))
		if e.InWindow == 0 {
			row = styDim.Render(row)
		}
		conns.rows = append(conns.rows, row)
	}

	detail := pane{title: "Detail", sel: -1, rows: liveDetail(src, src.Edges[esel], width)}
	return head + "\n" + renderPanes([3]pane{list, conns, detail}, v.focus, width, height-1)
}

func (v liveView) head(sources []topology.Source) string {
	total := 0
	for _, s := range sources {
		total += s.InWindow
	}
	state := styOK.Render("● live")
	if v.paused {
		state = styWarn.Render("‖ paused")
	}
	head := fmt.Sprintf("%s  %s in the last minute", state, count(total, "handshake"))
	if !v.polled.IsZero() {
		head += styDim.Render("  · read " + ago(v.polled) + ", every 5s · c clears")
	}
	if v.err != nil {
		head += "  " + styFail.Render(v.err.Error())
	}
	return head
}

func liveDetail(src topology.Source, e topology.LiveEdge, width int) []string {
	rows := []string{
		styHeading.Render(src.Name + " → " + e.Target()),
		styDim.Render(topology.Scope(e.Internal) + " · class " + e.Class),
		"",
		"address      " + addressText(e.Edge),
		"server name  " + e.SNI,
		"fingerprint  " + e.JA4,
		styDim.Render("             " + e.Client.String()),
		fmt.Sprintf("last minute  %d×", e.InWindow),
		fmt.Sprintf("since        %s, %d× · last %s", e.First.Format("15:04:05"), e.Handshakes, e.Last.Format("15:04:05")),
	}
	if len(src.Members) > 1 {
		rows = append(rows, "", styHeading.Render(fmt.Sprintf("%d hosts, same calls", len(src.Members))))
		rows = append(rows, wrap(strings.Join(src.Members, ", "), max(20, panelWidths(width)[2]-4))...)
	}
	rows = append(rows, "", styHeading.Render("recent"))
	for i := len(e.Recent) - 1; i >= 0; i-- {
		ev := e.Recent[i]
		rows = append(rows, fmt.Sprintf("%s  %s:%d → :%d", ev.Time.Format("15:04:05"), ev.FromName, ev.FromPort, ev.Port))
	}
	return rows
}

// wrap breaks text at spaces into lines of at most width.
func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len(line)+1+len(word) > width {
			lines, line = append(lines, line), ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return append(lines, line)
}
