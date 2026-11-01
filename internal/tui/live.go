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
	}
	return m, nil
}

type edge struct {
	from, to, service string
	internal          bool
	count             int
}

func (v liveView) render(width, height int) string {
	var b strings.Builder
	now := time.Now()
	var recent []kit.LiveEvent
	for _, e := range v.events {
		if now.Sub(e.Time) <= liveWindow {
			recent = append(recent, e)
		}
	}
	state := styOK.Render("● live")
	if v.paused {
		state = styWarn.Render("‖ paused")
	}
	head := fmt.Sprintf("%s  %s in the last minute", state, count(len(recent), "handshake"))
	if !v.polled.IsZero() {
		head += styDim.Render("  · read " + ago(v.polled) + ", every 5s")
	}
	b.WriteString(head + "\n")
	if v.err != nil {
		b.WriteString(styFail.Render(truncate(v.err.Error(), width)) + "\n")
	}
	if len(v.events) == 0 {
		b.WriteString(styDim.Render("\nNo live data. Live data comes from runs that are recording: start a capture\n(tlsinv capture start, or experiment/lab/lab.sh start) and traffic appears here within seconds."))
		return b.String()
	}

	edges := map[string]*edge{}
	for _, e := range recent {
		to := e.ToName
		if e.SNI != "" && to == e.To {
			to = e.SNI
		}
		k := e.FromName + "→" + to + "|" + e.JA4
		if edges[k] == nil {
			edges[k] = &edge{from: e.FromName, to: to, service: e.Client.String(), internal: e.ToName != e.To}
		}
		edges[k].count++
	}
	list := make([]*edge, 0, len(edges))
	for _, e := range edges {
		list = append(list, e)
	}
	// A fixed order: counts over a sliding minute change with every poll, and
	// sorting by them made the rows jump.
	sort.Slice(list, func(i, j int) bool {
		if list[i].internal != list[j].internal {
			return list[i].internal
		}
		if list[i].from != list[j].from {
			return list[i].from < list[j].from
		}
		if list[i].to != list[j].to {
			return list[i].to < list[j].to
		}
		return list[i].service < list[j].service
	})
	b.WriteString("\n" + styHeading.Render("WHO TALKS TO WHOM") + styDim.Render("  last minute") + "\n")
	maxCount := 1
	for _, e := range list {
		maxCount = max(maxCount, e.count)
	}
	edgeRows := min(len(list), max(3, (height-6)/2))
	for _, e := range list[:edgeRows] {
		bar := strings.Repeat("█", max(1, e.count*12/maxCount))
		scope := styDim.Render("ext")
		if e.internal {
			scope = styOK.Render("int")
		}
		b.WriteString(truncate(fmt.Sprintf("  %s %s → %s  %s %s  %s", scope, padRight(e.from, 16), padRight(e.to, 26),
			styOK.Render(padRight(bar, 12)), padRight(fmt.Sprintf("%d×", e.count), 5), styDim.Render(e.service)), width) + "\n")
	}

	b.WriteString("\n" + styHeading.Render("FEED") + styDim.Render("  newest first") + "\n")
	for i := len(v.events) - 1; i >= 0 && len(v.events)-1-i < height-edgeRows-8; i-- {
		e := v.events[i]
		to := e.ToName
		if e.SNI != "" {
			to += " " + styDim.Render("("+e.SNI+")")
		}
		b.WriteString(truncate(fmt.Sprintf("  %s  %s → %s  %s", e.Time.Format("15:04:05"), padRight(e.FromName, 16), padRight(to, 40), styDim.Render(e.JA4)), width) + "\n")
	}
	return b.String()
}
