package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RealSocius/tlsinv/kit"
)

type mapView struct {
	processed bool
	scroll    int
}

func (v mapView) key(m model, key string) model {
	switch key {
	case "s":
		m.mapv.processed = !m.mapv.processed
	case "up", "k":
		m.mapv.scroll = max(0, m.mapv.scroll-1)
	case "down", "j":
		m.mapv.scroll++
	}
	return m
}

// mapEdges is the live minute while a run is recording, the processed runs
// otherwise or when chosen.
func (m model) mapEdges() ([]kit.Edge, string) {
	if !m.mapv.processed {
		_, groups := m.liveEdges()
		var live []kit.Edge
		for _, g := range groups {
			for _, e := range g {
				live = append(live, e.Edge)
			}
		}
		if len(live) > 0 {
			kit.SortEdges(m.cfg, live)
			return live, "live, last minute"
		}
	}
	var all []kit.Edge
	for _, e := range m.inventory.edges {
		all = append(all, e...)
	}
	kit.SortEdges(m.cfg, all)
	return all, "processed runs"
}

func (m model) renderMap(width, height int) string {
	edges, source := m.mapEdges()
	head := styHeading.Render("MAP") + "  " + styDim.Render(source+" · s switches source")
	if len(edges) == 0 {
		return head + "\n" + styDim.Render("Nothing to draw yet: start a capture for live data, or process a run.")
	}
	links := kit.Links(edges)
	var lines []string

	lines = append(lines, "", styHeading.Render("internal"))
	byTarget := map[string][]kit.Link{}
	var targets []string
	for _, l := range links {
		if !l.Internal {
			continue
		}
		if _, ok := byTarget[l.To]; !ok {
			targets = append(targets, l.To)
		}
		byTarget[l.To] = append(byTarget[l.To], l)
	}
	sort.Strings(targets)
	if len(targets) == 0 {
		lines = append(lines, styDim.Render("  no host calls another host"))
	}
	for _, t := range targets {
		lines = append(lines, fanIn(byTarget[t], t)...)
		lines = append(lines, "")
	}

	byClass := map[string]map[string][]string{}
	counts := map[string]int{}
	for _, l := range links {
		if l.Internal {
			continue
		}
		if byClass[l.Class] == nil {
			byClass[l.Class] = map[string][]string{}
		}
		byClass[l.Class][l.To] = append(byClass[l.Class][l.To], l.From)
		counts[l.Class+"|"+l.To] += l.Handshakes
	}
	for _, class := range append(m.cfg.Priority(), "unclassified") {
		dests := byClass[class]
		if len(dests) == 0 {
			continue
		}
		lines = append(lines, styHeading.Render("external · "+class))
		var names []string
		for d := range dests {
			names = append(names, d)
		}
		sort.Strings(names)
		for _, d := range names {
			from := dests[d]
			sort.Strings(from)
			who := strings.Join(from, ", ")
			if len(from) > 4 {
				who = fmt.Sprintf("%s, … (%d hosts)", strings.Join(from[:3], ", "), len(from))
			}
			lines = append(lines, truncate(fmt.Sprintf("  %s ──▶ %s %s", padRight(who, 40), d, styDim.Render(fmt.Sprintf("%d×", counts[class+"|"+d]))), width))
		}
		lines = append(lines, "")
	}

	start := min(m.mapv.scroll, max(0, len(lines)-(height-1)))
	end := min(len(lines), start+height-1)
	return head + "\n" + strings.Join(lines[start:end], "\n")
}

// fanIn draws several hosts calling one target, the arrow on the middle row.
func fanIn(ls []kit.Link, target string) []string {
	sort.Slice(ls, func(i, j int) bool { return ls[i].From < ls[j].From })
	mid := len(ls) / 2
	var out []string
	for i, l := range ls {
		var joint string
		switch {
		case len(ls) == 1:
			joint = "──────▶ "
		case i == mid:
			joint = "──┼───▶ "
		case i == 0:
			joint = "──┐     "
		case i == len(ls)-1:
			joint = "──┘     "
		default:
			joint = "──┤     "
		}
		label := styDim.Render(fmt.Sprintf("%3d×", l.Handshakes))
		if l.New {
			label = styWarn.Render("new ") + label
		}
		line := "  " + padRight(l.From, 12) + " " + label + " " + joint
		if i == mid || len(ls) == 1 {
			line += styOK.Render(target)
		}
		out = append(out, line)
	}
	return out
}
