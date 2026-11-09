package tui

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/capture"
	"github.com/RealSocius/tlsinv/kit"
)

type inventoryView struct {
	edges     map[string][]kit.Edge
	errs      map[string]error
	focus     int
	host      int
	item      int
	filter    string
	filtering bool
	live      bool
	liveGen   int
	loadedAt  time.Time
	// refreshing is the server being synced or processed, one at a time;
	// refreshed and refreshErr are per server.
	refreshing string
	refreshed  map[string]time.Time
	refreshErr map[string]error
	recent     []kit.Handshake
	recentFor  string
	recentErr  error
}

type inventoryMsg struct {
	edges map[string][]kit.Edge
	errs  map[string]error
}

type handshakesMsg struct {
	key  string
	rows []kit.Handshake
	err  error
}

type liveTickMsg struct{ gen int }

type refreshMsg struct {
	server string
	err    error
}

func newInventoryView() inventoryView {
	return inventoryView{edges: map[string][]kit.Edge{}, errs: map[string]error{}, live: true,
		refreshed: map[string]time.Time{}, refreshErr: map[string]error{}}
}

// refreshDue starts bringing the next server up to date whose last refresh is
// a rotation old: by then its sensor has closed new files.
func (m model) refreshDue() (model, tea.Cmd) {
	if !m.inventory.live || m.inventory.refreshing != "" {
		return m, nil
	}
	for i := range m.cfg.Servers {
		s := m.cfg.Servers[i]
		rotate, err := time.ParseDuration(s.Capture.Rotate)
		if err != nil {
			rotate = capture.DefaultRotate
		}
		if time.Since(m.inventory.refreshed[s.Name]) < rotate {
			continue
		}
		m.inventory.refreshing = s.Name
		cfg := m.cfg
		return m, func() tea.Msg {
			return refreshMsg{server: s.Name, err: kit.Refresh(cfg, &s, io.Discard)}
		}
	}
	return m, nil
}

// liveEdgesOf are the live edges of one server.
func (m model) liveEdgesOf(server string) []kit.LiveEdge {
	var edges []kit.LiveEdge
	for _, e := range m.live.edges.Edges(m.cfg, time.Now()) {
		if e.Server == server {
			edges = append(edges, e)
		}
	}
	return edges
}

func (m model) loadInventory() tea.Cmd {
	cfg := m.cfg
	servers := append([]kit.Server(nil), cfg.Servers...)
	return func() tea.Msg {
		msg := inventoryMsg{edges: map[string][]kit.Edge{}, errs: map[string]error{}}
		for i := range servers {
			msg.edges[servers[i].Name], msg.errs[servers[i].Name] = kit.Edges(cfg, &servers[i])
		}
		return msg
	}
}

func liveTick(gen int) tea.Cmd {
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return liveTickMsg{gen} })
}

func (v *inventoryView) load(msg inventoryMsg) {
	v.edges, v.errs, v.loadedAt = msg.edges, msg.errs, time.Now()
}

// invHost is one host of one server, with what it calls and what calls it.
type invHost struct {
	server, ip, name string
	out, in          []kit.Edge
}

// hosts are the hosts of every server from its processed runs and, with
// live on, the live edges not processed yet.
func (m model) hosts() []invHost {
	v := m.inventory
	var list []invHost
	needle := strings.ToLower(v.filter)
	for _, s := range m.cfg.Servers {
		edges := v.edges[s.Name]
		if v.live {
			edges = kit.MergeLive(m.cfg, edges, m.liveEdgesOf(s.Name))
		}
		byIP := map[string]*invHost{}
		get := func(ip, name string) *invHost {
			if h, ok := byIP[ip]; ok {
				return h
			}
			byIP[ip] = &invHost{server: s.Name, ip: ip, name: name}
			return byIP[ip]
		}
		for _, e := range edges {
			get(e.From, e.FromName).out = append(get(e.From, e.FromName).out, e)
			if e.Internal {
				get(e.To, e.ToName).in = append(get(e.To, e.ToName).in, e)
			}
		}
		var hs []invHost
		for _, h := range byIP {
			if needle == "" || strings.Contains(strings.ToLower(h.name+" "+h.ip), needle) {
				hs = append(hs, *h)
			}
		}
		sort.Slice(hs, func(i, j int) bool { return hs[i].name < hs[j].name })
		list = append(list, hs...)
	}
	return list
}

type itemKind int

const (
	itemHeading itemKind = iota
	itemIn
	itemOut
)

type invItem struct {
	kind  itemKind
	title string
	edge  kit.Edge
}

// items is what the host does: who calls it first, then its own calls,
// grouped by class in priority order.
func (m model) items(h invHost) []invItem {
	var items []invItem
	if len(h.in) > 0 {
		items = append(items, invItem{kind: itemHeading, title: "called by"})
		for _, e := range h.in {
			items = append(items, invItem{kind: itemIn, edge: e})
		}
	}
	class := ""
	for _, e := range h.out {
		if e.ClassOf() != class {
			class = e.ClassOf()
			items = append(items, invItem{kind: itemHeading, title: class})
		}
		items = append(items, invItem{kind: itemOut, edge: e})
	}
	return items
}

func (v inventoryView) key(m model, key string) (tea.Model, tea.Cmd) {
	hosts := m.hosts()
	switch key {
	case "left", "h", "esc":
		m.inventory.focus = max(0, m.inventory.focus-1)
		return m, nil
	case "right", "l", "enter":
		m.inventory.focus = min(2, m.inventory.focus+1)
		return m, m.loadRecent()
	case "1", "2", "3":
		m.inventory.focus = int(key[0] - '1')
		return m, m.loadRecent()
	case "up", "k", "down", "j":
		by := 1
		if key == "up" || key == "k" {
			by = -1
		}
		switch m.inventory.focus {
		case 0:
			m.inventory.host = max(0, min(len(hosts)-1, m.inventory.host+by))
			m.inventory.item = 0
			m.inventory.item = m.nextItem(0)
		case 1:
			m.inventory.item = m.nextItem(by)
		}
		return m, m.loadRecent()
	case "/":
		m.inventory.filtering = true
	case "r":
		if len(hosts) > 0 {
			h := hosts[min(m.inventory.host, len(hosts)-1)]
			f := newRenameForm(h.server, h.ip, h.name)
			m.rename = &f
			return m, f.input.Focus()
		}
	case "L":
		m.inventory.live = !m.inventory.live
		m.inventory.liveGen++
		if m.inventory.live {
			m.status, m.statusErr = "live: live connections plus a sync every rotation", false
			m, cmd := m.refreshDue()
			return m, tea.Batch(m.loadInventory(), liveTick(m.inventory.liveGen), cmd)
		}
		m.status = "live off: processed runs only"
	case "R":
		return m, m.loadInventory()
	}
	return m, nil
}

func (v inventoryView) filterKey(m model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		m.inventory.filtering = false
		if msg.String() == "esc" {
			m.inventory.filter = ""
		}
	case "backspace":
		if r := []rune(m.inventory.filter); len(r) > 0 {
			m.inventory.filter = string(r[:len(r)-1])
		}
	default:
		if t := msg.Key().Text; t != "" {
			m.inventory.filter += t
		}
	}
	m.inventory.host, m.inventory.item = 0, 0
	return m, nil
}

// nextItem moves the cursor by one connection, stepping over the group
// headings, which cannot be selected.
func (m model) nextItem(by int) int {
	h, _, ok := m.selected()
	if !ok {
		return 0
	}
	items := m.items(h)
	i := m.inventory.item
	for step := 0; step < len(items); step++ {
		next := i + by
		if by == 0 {
			next, by = i, 1
		}
		if next < 0 || next >= len(items) {
			return i
		}
		i = next
		if items[i].kind != itemHeading {
			return i
		}
	}
	return i
}

// selected is the host and the connection under the cursor, if any.
func (m model) selected() (invHost, *invItem, bool) {
	hosts := m.hosts()
	if len(hosts) == 0 {
		return invHost{}, nil, false
	}
	h := hosts[min(m.inventory.host, len(hosts)-1)]
	items := m.items(h)
	if len(items) == 0 {
		return h, nil, true
	}
	it := items[min(m.inventory.item, len(items)-1)]
	return h, &it, true
}

func edgeKey(e kit.Edge) string { return e.Server + "|" + e.From + "|" + e.To + "|" + e.JA4 }

// loadRecent fetches the handshakes behind the selected connection.
func (m model) loadRecent() tea.Cmd {
	_, it, ok := m.selected()
	if !ok || it == nil || it.kind == itemHeading || it.edge.Live || edgeKey(it.edge) == m.inventory.recentFor {
		return nil
	}
	s, err := m.cfg.Server(it.edge.Server)
	if err != nil {
		return nil
	}
	e := it.edge
	return func() tea.Msg {
		rows, err := kit.Handshakes(s, e.From, e.JA4)
		var match []kit.Handshake
		for _, r := range rows {
			if r.Dst == e.To {
				match = append(match, r)
			}
		}
		return handshakesMsg{key: edgeKey(e), rows: match, err: err}
	}
}

func (m model) renderInventory(width, height int) string {
	v := m.inventory
	head := styHeading.Render("INVENTORY")
	if v.filter != "" || v.filtering {
		head += "  filter: " + v.filter
		if v.filtering {
			head += "▏"
		}
	}
	if !v.loadedAt.IsZero() {
		head += "  " + styDim.Render("read "+ago(v.loadedAt))
	}
	if v.live {
		for _, s := range m.cfg.Servers {
			switch {
			case v.refreshing == s.Name:
				head += "  " + styWarn.Render("syncing "+s.Name+" …")
			case v.refreshErr[s.Name] != nil:
				head += "  " + styFail.Render(s.Name+" sync: "+v.refreshErr[s.Name].Error())
			case !v.refreshed[s.Name].IsZero():
				head += "  " + styDim.Render(s.Name+" synced "+ago(v.refreshed[s.Name]))
			}
		}
	}
	for name, err := range v.errs {
		if err != nil {
			head += "  " + styFail.Render(name+": "+err.Error())
		}
	}
	if len(m.cfg.Servers) == 0 {
		return head + "\n" + styDim.Render("No servers yet. Add one on the Servers tab.")
	}
	hosts := m.hosts()
	if len(hosts) == 0 {
		return head + "\n" + styDim.Render("No processed runs and no live data yet. On the Servers tab, start a capture or process a run.")
	}

	hp := pane{title: "Hosts", sel: min(v.host, len(hosts)-1)}
	for _, h := range hosts {
		hp.rows = append(hp.rows, fmt.Sprintf("%s %s", padRight(h.name, 16), styDim.Render(fmt.Sprintf("↑%d ↓%d", len(h.out), len(h.in)))))
	}
	h := hosts[hp.sel]

	items := m.items(h)
	ip := pane{title: "Connections · " + h.name, sel: min(v.item, max(0, len(items)-1))}
	for _, it := range items {
		switch it.kind {
		case itemHeading:
			ip.rows = append(ip.rows, styHeading.Render(it.title))
		case itemIn:
			ip.rows = append(ip.rows, fmt.Sprintf("  ← %s %s %s", padRight(it.edge.FromName, 24),
				padRight(styDim.Render(strings.SplitN(it.edge.JA4, "_", 2)[0]), 11), seenText(it.edge)))
		default:
			ip.rows = append(ip.rows, fmt.Sprintf("  → %s %s %s", padRight(it.edge.Target(), 24),
				padRight(styDim.Render(strings.SplitN(it.edge.JA4, "_", 2)[0]), 11), seenText(it.edge)))
		}
	}

	dp := pane{title: "Detail", sel: -1}
	if len(items) > 0 {
		it := items[ip.sel]
		if it.kind == itemHeading {
			dp.rows = []string{styHeading.Render(it.title), styDim.Render("select a connection below it")}
		} else {
			dp.rows = edgeDetail(it.edge)
			dp.rows = append(dp.rows, "", styHeading.Render("recent handshakes"))
			switch {
			case it.edge.Live:
				dp.rows = append(dp.rows, styWarn.Render("live, not processed yet"), styDim.Render("the Live tab shows them; the processed row replaces this one after the next sync"))
			case v.recentFor != edgeKey(it.edge):
				dp.rows = append(dp.rows, styDim.Render("loading …"))
			case v.recentErr != nil:
				dp.rows = append(dp.rows, styFail.Render(v.recentErr.Error()))
			default:
				for i, r := range v.recent {
					if i == 10 {
						break
					}
					dp.rows = append(dp.rows, fmt.Sprintf("%s  %s", r.Time.Format("01-02 15:04:05"), styDim.Render(r.Run)))
				}
			}
		}
	}
	return head + "\n" + renderPanes([3]pane{hp, ip, dp}, v.focus, width, height-1)
}

func edgeDetail(e kit.Edge) []string {
	scope := "external"
	if e.Internal {
		scope = "internal"
	}
	process := styDim.Render("unknown (only lab runs have an oracle)")
	switch {
	case len(e.Processes) > 1:
		process = styWarn.Render(describeAll(e.Processes)) + styDim.Render(" · shared fingerprint")
	case len(e.Processes) == 1:
		process = styOK.Render(describeAll(e.Processes))
	}
	rows := []string{
		styHeading.Render(e.FromName + " → " + e.Target()),
		styDim.Render(scope + " · class " + e.Class),
		"",
		"process      " + process,
		"address      " + addressText(e),
		"server name  " + e.SNI,
		"fingerprint  " + e.JA4,
		styDim.Render("             " + e.Client.String()),
		fmt.Sprintf("seen         %d× · %s – %s", e.Handshakes, e.First.Format("01-02 15:04"), e.Last.Format("01-02 15:04")),
	}
	if e.New {
		rows = append(rows, styWarn.Render("new: first seen "+ago(e.First)))
	}
	return rows
}

// seenText is how often an edge was seen; a live edge says so instead.
func seenText(e kit.Edge) string {
	if e.Live {
		return styWarn.Render(fmt.Sprintf("live %d×", e.Handshakes))
	}
	return styDim.Render(fmt.Sprintf("%d×", e.Handshakes))
}

func describeAll(labels []string) string {
	described := make([]string, len(labels))
	for i, l := range labels {
		described[i] = kit.DescribeProcess(l)
	}
	return strings.Join(described, ", ")
}

func addressText(e kit.Edge) string {
	if e.Addresses > 1 {
		return fmt.Sprintf("%s and %d more (one name, several addresses)", e.To, e.Addresses-1)
	}
	return e.To
}
