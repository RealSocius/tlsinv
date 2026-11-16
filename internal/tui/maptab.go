package tui

import (
	"fmt"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology"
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
func (m model) mapEdges() ([]topology.Edge, string) {
	if !m.mapv.processed {
		if live := m.liveMapEdges(); len(live) > 0 {
			topology.SortEdges(m.cfg.Classes(), live)
			return live, "live, last minute"
		}
	}
	var all []topology.Edge
	for _, e := range m.inventory.edges {
		all = append(all, e...)
	}
	topology.SortEdges(m.cfg.Classes(), all)
	return all, "processed runs"
}

func (m model) renderMap(width, height int) string {
	edges, source := m.mapEdges()
	head := styHeading.Render("MAP") + "  " + styDim.Render(source+" · s switches source")
	if len(edges) == 0 {
		return head + "\n" + styDim.Render("Nothing to draw yet: start a capture for live data, or process a run.")
	}
	tm := topology.NewMap(edges)
	var lines []string

	lines = append(lines, "", styHeading.Render("internal"))
	if len(tm.Internal) == 0 {
		lines = append(lines, styDim.Render("  no host calls another host"))
	}
	for _, f := range tm.Internal {
		lines = append(lines, fanIn(f)...)
		lines = append(lines, "")
	}

	for _, class := range append(m.cfg.Classes().Priority, topology.ClassUnclassified) {
		dests := tm.External[class]
		if len(dests) == 0 {
			continue
		}
		lines = append(lines, styHeading.Render("external · "+class))
		for _, d := range dests {
			who := strings.Join(d.From, ", ")
			if len(d.From) > 4 {
				who = fmt.Sprintf("%s, … (%d hosts)", strings.Join(d.From[:3], ", "), len(d.From))
			}
			lines = append(lines, truncate(fmt.Sprintf("  %s ──▶ %s %s", padRight(who, 40), d.Name, styDim.Render(fmt.Sprintf("%d×", d.Handshakes))), width))
		}
		lines = append(lines, "")
	}

	start := min(m.mapv.scroll, max(0, len(lines)-(height-1)))
	end := min(len(lines), start+height-1)
	return head + "\n" + strings.Join(lines[start:end], "\n")
}

// fanIn draws several hosts calling one target, the arrow on the middle row.
func fanIn(f topology.FanIn) []string {
	ls := f.Links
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
			line += styOK.Render(f.Target)
		}
		out = append(out, line)
	}
	return out
}
