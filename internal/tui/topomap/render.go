package topomap

import (
	"fmt"
	"slices"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const (
	callersWidth   = 40
	fanCallerWidth = 12
)

// View draws internal fan-ins first, then external destinations by class in
// priority order, scrolled to fit height.
func (tab Tab) View(
	width, height int,
	classes topology.Classes,
	liveEdges *topology.LiveEdges,
	processedEdges map[string][]topology.Edge,
) string {
	edges, source := tab.mapEdges(classes, liveEdges, processedEdges)
	header := draw.Heading.Render("MAP") + "  " + draw.Dim.Render(source+" · s switches source")
	if len(edges) == 0 {
		return header + "\n" + draw.Dim.Render("Nothing to draw yet: start a capture for live data, or process a run.")
	}

	callMap := topology.NewMap(edges)
	lines := slices.Concat(internalLines(callMap), externalLines(callMap, classes, width))
	start := min(tab.scroll, max(0, len(lines)-(height-1)))
	end := min(len(lines), start+height-1)

	return header + "\n" + strings.Join(lines[start:end], "\n")
}

// internalLines are the fan-ins of hosts calling other hosts.
func internalLines(callMap topology.TrafficMap) []string {
	lines := []string{"", draw.Heading.Render("internal")}
	if len(callMap.InternalFanIns) == 0 {
		lines = append(lines, draw.Dim.Render("  no host calls another host"))
	}
	for _, fan := range callMap.InternalFanIns {
		lines = append(lines, fanIn(fan)...)
		lines = append(lines, "")
	}

	return lines
}

// externalLines are the external destinations, one block per class in
// priority order.
func externalLines(callMap topology.TrafficMap, classes topology.Classes, width int) []string {
	var lines []string
	for _, class := range append(classes.Priority, topology.ClassUnclassified) {
		destinations := callMap.ExternalDestinations[class]
		if len(destinations) == 0 {
			continue
		}
		lines = append(lines, classLines(class, destinations, width)...)
	}

	return lines
}

// classLines are the destinations of one class under its heading.
func classLines(class string, destinations []topology.Destination, width int) []string {
	lines := make([]string, 0, len(destinations)+2)
	lines = append(lines, draw.Heading.Render("external · "+class))
	for _, destination := range destinations {
		lines = append(lines, destinationRow(destination, width))
	}

	return append(lines, "")
}

// destinationRow is one destination with its callers, the first three when
// there are more than four.
func destinationRow(destination topology.Destination, width int) string {
	callers := strings.Join(destination.From, ", ")
	if len(destination.From) > 4 {
		callers = fmt.Sprintf("%s, … (%d hosts)", strings.Join(destination.From[:3], ", "), len(destination.From))
	}

	return draw.Truncate(fmt.Sprintf("  %s ──▶ %s %s", draw.PadRight(callers, callersWidth), destination.Name, draw.Dim.Render(fmt.Sprintf("%d×", destination.Handshakes))), width)
}

// fanIn draws several hosts calling one target, the arrow on the middle row.
func fanIn(fan topology.FanIn) []string {
	links := fan.Links
	middle := len(links) / 2
	lines := make([]string, 0, len(links))
	for linkIndex, link := range links {
		joint := fanJoint(linkIndex, len(links), middle)
		label := draw.Dim.Render(fmt.Sprintf("%3d×", link.Handshakes))
		if link.New {
			label = draw.Warn.Render("new ") + label
		}
		row := "  " + draw.PadRight(link.From, fanCallerWidth) + " " + label + " " + joint
		if linkIndex == middle {
			row += draw.OK.Render(fan.Target)
		}
		lines = append(lines, row)
	}

	return lines
}

// fanJoint is the arrow piece of link linkIndex out of count, pointing at
// the target on the middle row.
func fanJoint(linkIndex, count, middle int) string {
	switch {
	case count == 1:
		return "──────▶ "
	case linkIndex == middle:
		return "──┼───▶ "
	case linkIndex == 0:
		return "──┐     "
	case linkIndex == count-1:
		return "──┘     "
	default:
		return "──┤     "
	}
}
