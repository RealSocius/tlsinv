package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/kit"
)

const (
	livePoll   = 5 * time.Second
	liveWindow = time.Minute
	liveKeep   = 500
)

type liveView struct {
	focus   int
	group   int
	edge    int
	readers map[string]*kit.LiveReader
	seen    map[string]bool
	events  []kit.LiveEvent
	err     error
	polled  time.Time
	gen     int
	paused  bool
}

type livePollMsg struct {
	gen    int
	events []kit.LiveEvent
	err    error
}

type liveFeedTickMsg struct{ gen int }

func newLiveView() liveView {
	return liveView{readers: map[string]*kit.LiveReader{}, seen: map[string]bool{}}
}

func (m model) pollLive() tea.Cmd {
	gen := m.live.gen
	var readers []*kit.LiveReader
	for i := range m.cfg.Servers {
		s := &m.cfg.Servers[i]
		r, ok := m.live.readers[s.Name]
		if !ok {
			r = kit.NewLiveReader(s)
			m.live.readers[s.Name] = r
		}
		readers = append(readers, r)
	}
	return func() tea.Msg {
		var all []kit.LiveEvent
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

// add keeps one event per connection: a connection between two hosts that
// both run a sensor is seen by both.
func (v *liveView) add(msg livePollMsg) {
	v.err, v.polled = msg.err, time.Now()
	for _, e := range msg.events {
		key := fmt.Sprintf("%s:%d>%s:%d", e.From, e.FromPort, e.To, e.Port)
		if v.seen[key] {
			continue
		}
		v.seen[key] = true
		v.events = append(v.events, e)
	}
	sort.Slice(v.events, func(i, j int) bool { return v.events[i].Time.Before(v.events[j].Time) })
	if len(v.events) > liveKeep {
		v.events = v.events[len(v.events)-liveKeep:]
		v.seen = map[string]bool{}
		for _, e := range v.events {
			v.seen[fmt.Sprintf("%s:%d>%s:%d", e.From, e.FromPort, e.To, e.Port)] = true
		}
	}
}

func (v liveView) key(m model, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "space", " ":
		m.live.paused = !m.live.paused
	case "c":
		m.live.events, m.live.seen = nil, map[string]bool{}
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
		v.group = max(0, v.group+by)
		v.edge = 0
	case 1:
		v.edge = max(0, v.edge+by)
	}
}

// liveEdge is one host talking to one destination with one fingerprint in
// the last minute.
type liveEdge struct {
	kit.Edge
	events    []kit.LiveEvent
	addresses map[string]bool
}

// liveTarget is the destination as kit.Edge.Target reads it, so live and
// processed connections are keyed alike.
func liveTarget(e kit.LiveEvent) string {
	switch {
	case e.ToName != e.To:
		return e.ToName
	case e.SNI != "":
		return e.SNI
	default:
		return e.To
	}
}

// liveEdges groups the last minute by class, in priority order.
func (m model) liveEdges() ([]string, map[string][]liveEdge) {
	now := time.Now()
	byKey := map[string]*liveEdge{}
	for _, e := range m.live.events {
		if now.Sub(e.Time) > liveWindow {
			continue
		}
		k := e.FromName + "\x00" + liveTarget(e) + "\x00" + e.JA4
		le, ok := byKey[k]
		if !ok {
			internal := e.ToName != e.To || kit.Internal(e.To, nil)
			le = &liveEdge{Edge: kit.Edge{From: e.From, FromName: e.FromName, To: e.To, ToName: e.ToName, SNI: e.SNI,
				JA4: e.JA4, Client: e.Client, Internal: internal, Class: m.cfg.Classify(internal, e.SNI), First: e.Time},
				addresses: map[string]bool{}}
			byKey[k] = le
		}
		le.Handshakes++
		le.Last = e.Time
		le.events = append(le.events, e)
		if !le.addresses[e.To] {
			le.addresses[e.To] = true
			le.Addresses++
		}
	}
	all := make([]kit.Edge, 0, len(byKey))
	for _, le := range byKey {
		all = append(all, le.Edge)
	}
	kit.SortEdges(m.cfg, all)
	groups := map[string][]liveEdge{}
	var order []string
	for _, e := range all {
		k := e.FromName + "\x00" + e.Target() + "\x00" + e.JA4
		if _, ok := groups[e.ClassOf()]; !ok {
			order = append(order, e.ClassOf())
		}
		groups[e.ClassOf()] = append(groups[e.ClassOf()], *byKey[k])
	}
	return order, groups
}

func (m model) renderLive(width, height int) string {
	v := m.live
	order, groups := m.liveEdges()
	total := 0
	for _, g := range groups {
		for _, e := range g {
			total += e.Handshakes
		}
	}
	state := styOK.Render("● live")
	if v.paused {
		state = styWarn.Render("‖ paused")
	}
	head := fmt.Sprintf("%s  %s in the last minute", state, count(total, "handshake"))
	if !v.polled.IsZero() {
		head += styDim.Render("  · read " + ago(v.polled) + ", every 5s")
	}
	if v.err != nil {
		head += "  " + styFail.Render(v.err.Error())
	}
	if total == 0 {
		return head + "\n" + styDim.Render("\nNo live data. Live data comes from runs that are recording: start a capture\n(tlsinv capture start, or experiment/lab/lab.sh start) and traffic appears here within seconds.")
	}

	group := min(v.group, len(order)-1)
	var classes pane
	classes.title, classes.sel = "Classes", group
	for _, c := range order {
		n := 0
		for _, e := range groups[c] {
			n += e.Handshakes
		}
		classes.rows = append(classes.rows, fmt.Sprintf("%-18s %4d", c, n))
	}

	edges := groups[order[group]]
	sel := min(v.edge, len(edges)-1)
	list := pane{title: "Connections · " + order[group], sel: sel}
	for _, e := range edges {
		list.rows = append(list.rows, fmt.Sprintf("%s → %s %s %s", padRight(e.FromName, 10), padRight(e.Target(), 22),
			padRight(styDim.Render(strings.SplitN(e.JA4, "_", 2)[0]), 11), styDim.Render(fmt.Sprintf("%d×", e.Handshakes))))
	}

	e := edges[sel]
	detail := pane{title: "Detail", sel: -1}
	scope := "external"
	if e.Internal {
		scope = "internal"
	}
	detail.rows = []string{
		styHeading.Render(e.FromName + " → " + e.Target()),
		styDim.Render(scope + " · class " + e.Class),
		"",
		"address      " + addressText(e.Edge),
		"server name  " + e.SNI,
		"fingerprint  " + e.JA4,
		styDim.Render("             " + e.Client.String()),
		fmt.Sprintf("last minute  %d× · last %s", e.Handshakes, e.Last.Format("15:04:05")),
		"",
		styHeading.Render("recent"),
	}
	for i := len(e.events) - 1; i >= 0 && len(e.events)-1-i < 8; i-- {
		ev := e.events[i]
		detail.rows = append(detail.rows, fmt.Sprintf("%s  :%d → :%d", ev.Time.Format("15:04:05"), ev.FromPort, ev.Port))
	}
	return head + "\n" + renderPanes([3]pane{classes, list, detail}, v.focus, width, height-1)
}
