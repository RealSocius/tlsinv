package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/kit"
)

type rowKind int

const (
	rowServer rowKind = iota
	rowHost
	rowService
)

type row struct {
	kind    rowKind
	server  string
	host    kit.Host
	service kit.Service
}

type inventoryView struct {
	hosts     map[string][]kit.Host
	errs      map[string]error
	open      map[string]bool
	sel       int
	filter    string
	filtering bool
	live      bool
	liveGen   int
	loadedAt  time.Time
}

type inventoryMsg struct {
	hosts map[string][]kit.Host
	errs  map[string]error
}

type liveTickMsg struct{ gen int }

func newInventoryView() inventoryView {
	return inventoryView{hosts: map[string][]kit.Host{}, errs: map[string]error{}, open: map[string]bool{}}
}

func (m model) loadInventory() tea.Cmd {
	servers := append([]kit.Server(nil), m.cfg.Servers...)
	return func() tea.Msg {
		msg := inventoryMsg{hosts: map[string][]kit.Host{}, errs: map[string]error{}}
		for i := range servers {
			hosts, err := kit.Inventory(&servers[i])
			msg.hosts[servers[i].Name], msg.errs[servers[i].Name] = hosts, err
		}
		return msg
	}
}

func liveTick(gen int) tea.Cmd {
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return liveTickMsg{gen} })
}

func (v *inventoryView) load(msg inventoryMsg) {
	v.hosts, v.errs, v.loadedAt = msg.hosts, msg.errs, time.Now()
	for name := range msg.hosts {
		if _, seen := v.open["s:"+name]; !seen {
			v.open["s:"+name] = true
		}
	}
}

func (v inventoryView) rows(servers []kit.Server) []row {
	var rows []row
	needle := strings.ToLower(v.filter)
	for _, s := range servers {
		rows = append(rows, row{kind: rowServer, server: s.Name})
		if !v.open["s:"+s.Name] {
			continue
		}
		for _, h := range v.hosts[s.Name] {
			services := h.Services
			if needle != "" && !strings.Contains(strings.ToLower(h.Name+" "+h.IP), needle) {
				services = nil
				for _, svc := range h.Services {
					if strings.Contains(strings.ToLower(svc.JA4+" "+strings.Join(svc.Labels, " ")), needle) {
						services = append(services, svc)
					}
				}
				if len(services) == 0 {
					continue
				}
			}
			rows = append(rows, row{kind: rowHost, server: s.Name, host: h})
			if v.open["h:"+s.Name+"/"+h.IP] || needle != "" {
				for _, svc := range services {
					rows = append(rows, row{kind: rowService, server: s.Name, host: h, service: svc})
				}
			}
		}
	}
	return rows
}

func (v inventoryView) key(m model, key string) (tea.Model, tea.Cmd) {
	rows := v.rows(m.cfg.Servers)
	m.inventory.sel = max(0, min(m.inventory.sel, len(rows)-1))
	var cur *row
	if len(rows) > 0 {
		cur = &rows[m.inventory.sel]
	}
	switch key {
	case "up", "k":
		m.inventory.sel = max(0, m.inventory.sel-1)
	case "down", "j":
		m.inventory.sel = min(len(rows)-1, m.inventory.sel+1)
	case "space", " ":
		if cur != nil {
			k := foldKey(*cur)
			m.inventory.open[k] = !m.inventory.open[k]
		}
	case "enter":
		if cur == nil || cur.kind == rowServer {
			if cur != nil {
				m.inventory.open["s:"+cur.server] = !m.inventory.open["s:"+cur.server]
			}
			return m, nil
		}
		d := newDetails(*cur)
		m.details = &d
		s, err := m.cfg.Server(cur.server)
		if err != nil {
			d.err = err
			return m, nil
		}
		ip, ja4 := cur.host.IP, cur.service.JA4
		cmds := []tea.Cmd{func() tea.Msg {
			rows, err := kit.Handshakes(s, ip, ja4)
			return handshakesMsg{rows, err}
		}}
		if cur.kind == rowHost {
			cmds = append(cmds, func() tea.Msg {
				t, err := kit.HostTalks(s, ip)
				return talksMsg{t, err}
			})
		}
		return m, tea.Batch(cmds...)
	case "/":
		m.inventory.filtering = true
	case "r":
		if cur != nil && cur.kind != rowServer {
			f := newRenameForm(cur.server, cur.host.IP, cur.host.Name)
			m.rename = &f
			return m, f.input.Focus()
		}
	case "L":
		m.inventory.live = !m.inventory.live
		m.inventory.liveGen++
		if m.inventory.live {
			m.status, m.statusErr = "live: inventory re-read every minute", false
			return m, tea.Batch(m.loadInventory(), liveTick(m.inventory.liveGen))
		}
		m.status = "live off"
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
	m.inventory.sel = 0
	return m, nil
}

func foldKey(r row) string {
	if r.kind == rowServer {
		return "s:" + r.server
	}
	return "h:" + r.server + "/" + r.host.IP
}

func (v inventoryView) render(servers []kit.Server, width, height int) string {
	rows := v.rows(servers)
	var b strings.Builder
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
	b.WriteString(head + "\n")
	if len(servers) == 0 {
		b.WriteString(styDim.Render("No servers yet. Add one on the Servers tab."))
		return b.String()
	}
	start := max(0, v.sel-(height-3))
	for i := start; i < len(rows) && i-start < height-1; i++ {
		line := v.rowText(rows[i], width-2)
		if i == v.sel {
			line = stySelected.Render("▸ " + line)
		} else {
			line = "  " + line
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (v inventoryView) rowText(r row, width int) string {
	switch r.kind {
	case rowServer:
		arrow := "▸"
		if v.open["s:"+r.server] {
			arrow = "▾"
		}
		if err := v.errs[r.server]; err != nil {
			return truncate(arrow+" "+r.server+"  "+styFail.Render(err.Error()), width)
		}
		services := 0
		for _, h := range v.hosts[r.server] {
			services += len(h.Services)
		}
		return truncate(fmt.Sprintf("%s %s  %s", arrow, styHeading.Render(r.server),
			styDim.Render(count(len(v.hosts[r.server]), "host")+" · "+count(services, "service"))), width)
	case rowHost:
		arrow := "▸"
		if v.open["h:"+r.server+"/"+r.host.IP] {
			arrow = "▾"
		}
		name := r.host.Name
		if name != r.host.IP {
			name += " " + styDim.Render("("+r.host.IP+")")
		}
		total, last := 0, time.Time{}
		for _, s := range r.host.Services {
			total += s.Handshakes
			if s.Last.After(last) {
				last = s.Last
			}
		}
		return truncate(fmt.Sprintf("  %s %s  %s", arrow, name,
			styDim.Render(count(len(r.host.Services), "service")+" · "+count(total, "handshake")+" · seen "+ago(last))), width)
	default:
		who := styDim.Render("unknown process")
		switch {
		case len(r.service.Labels) > 1:
			who = styWarn.Render("⚠ shared: " + strings.Join(r.service.Labels, " + "))
		case len(r.service.Labels) == 1:
			who = styOK.Render(kit.DescribeProcess(r.service.Labels[0]))
		}
		return truncate(fmt.Sprintf("      %s  %s  %s  %s", padRight(who, 30), padRight(styDim.Render(r.service.Client.String()), 44),
			padRight("→ "+strings.Join(r.service.TalksTo, ", "), 46), styDim.Render(fmt.Sprintf("%d×", r.service.Handshakes))), width)
	}
}

func describeAll(labels []string) string {
	described := make([]string, len(labels))
	for i, l := range labels {
		described[i] = kit.DescribeProcess(l)
	}
	return strings.Join(described, ", ")
}
