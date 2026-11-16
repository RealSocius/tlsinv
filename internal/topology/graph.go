package topology

import (
	"fmt"
	"slices"
	"strings"
)

// Link is all edges between one host and one target, whatever fingerprint.
// Class is what the target is; New marks a link that appeared recently, which
// is a property of the connection, not of the target.
type Link struct {
	From, To, Class string
	Internal, New   bool
	Handshakes      int
	Labels          []string
}

// links folds edges into one link per host and target, in the edges' order.
func links(edges []Edge) []Link {
	byKey := map[string]*Link{}
	var order []string
	for _, e := range edges {
		k := e.FromName + "\x00" + e.Target()
		l, ok := byKey[k]
		if !ok {
			l = &Link{From: e.FromName, To: e.Target(), Class: e.Class, Internal: e.Internal}
			byKey[k] = l
			order = append(order, k)
		}
		l.Handshakes += e.Handshakes
		l.New = l.New || e.New
		for _, p := range e.Processes {
			if !slices.Contains(l.Labels, p) {
				l.Labels = append(l.Labels, p)
			}
		}
	}
	out := make([]Link, 0, len(order))
	for _, k := range order {
		slices.Sort(byKey[k].Labels)
		out = append(out, *byKey[k])
	}
	return out
}

// Map is who calls whom, folded into links. Nodes is every host and target
// once, as the links first name it; Internal the links into each internal
// target; External the external targets of each class with their callers.
type Map struct {
	Links    []Link
	Nodes    []Node
	Internal []FanIn
	External map[string][]Destination
}

// Node is a host or target; an external one belongs to the class of the
// link that first named it.
type Node struct {
	Name     string
	Internal bool
	Class    string
}

// FanIn is every link into one internal target, ordered by caller.
type FanIn struct {
	Target string
	Links  []Link
}

// Destination is an external target, its callers by name and how often they
// called it.
type Destination struct {
	Name       string
	From       []string
	Handshakes int
}

// NewMap folds edges into links and groups them by target.
func NewMap(edges []Edge) Map {
	m := Map{Links: links(edges), External: map[string][]Destination{}}
	seen := map[string]bool{}
	fanIn := map[string][]Link{}
	destinations := map[string]map[string]*Destination{}
	for _, l := range m.Links {
		for _, n := range []Node{{Name: l.From, Internal: true}, {Name: l.To, Internal: l.Internal, Class: l.Class}} {
			if !seen[n.Name] {
				seen[n.Name] = true
				m.Nodes = append(m.Nodes, n)
			}
		}
		if l.Internal {
			fanIn[l.To] = append(fanIn[l.To], l)
			continue
		}
		if destinations[l.Class] == nil {
			destinations[l.Class] = map[string]*Destination{}
		}
		d, ok := destinations[l.Class][l.To]
		if !ok {
			d = &Destination{Name: l.To}
			destinations[l.Class][l.To] = d
		}
		d.From = append(d.From, l.From)
		d.Handshakes += l.Handshakes
	}
	for target, ls := range fanIn {
		slices.SortFunc(ls, func(a, b Link) int { return strings.Compare(a.From, b.From) })
		m.Internal = append(m.Internal, FanIn{Target: target, Links: ls})
	}
	slices.SortFunc(m.Internal, func(a, b FanIn) int { return strings.Compare(a.Target, b.Target) })
	for class, byName := range destinations {
		for _, d := range byName {
			slices.Sort(d.From)
			m.External[class] = append(m.External[class], *d)
		}
		slices.SortFunc(m.External[class], func(a, b Destination) int { return strings.Compare(a.Name, b.Name) })
	}
	return m
}

// Graph formats.
const (
	FormatMermaid = "mermaid"
	FormatDot     = "dot"
)

// Graph renders who calls whom as Mermaid or Graphviz DOT. Internal hosts
// are plain nodes; external destinations are grouped by class.
func Graph(classes Classes, m Map, format string) (string, error) {
	id := map[string]string{}
	external := map[string][]string{}
	var internal []string
	for i, n := range m.Nodes {
		id[n.Name] = fmt.Sprintf("n%d", i)
		if n.Internal {
			internal = append(internal, n.Name)
		} else {
			external[n.Class] = append(external[n.Class], n.Name)
		}
	}
	label := func(l Link) string {
		text := fmt.Sprintf("%d×", l.Handshakes)
		if len(l.Labels) > 0 {
			text = strings.Join(l.Labels, "+") + " " + text
		}
		if l.New {
			text = "new · " + text
		}
		return text
	}
	var b strings.Builder
	switch format {
	case FormatMermaid:
		b.WriteString("flowchart LR\n")
		for _, n := range internal {
			fmt.Fprintf(&b, "  %s[%q]\n", id[n], n)
		}
		for _, class := range classes.Priority {
			if len(external[class]) == 0 {
				continue
			}
			fmt.Fprintf(&b, "  subgraph %s[%q]\n", strings.ReplaceAll(class, "-", "_"), class)
			for _, n := range external[class] {
				fmt.Fprintf(&b, "    %s([%q])\n", id[n], n)
			}
			b.WriteString("  end\n")
		}
		for _, l := range m.Links {
			fmt.Fprintf(&b, "  %s -->|%q| %s\n", id[l.From], label(l), id[l.To])
		}
	case FormatDot:
		b.WriteString("digraph tlsinv {\n  rankdir=LR;\n  node [shape=box];\n")
		for _, n := range internal {
			fmt.Fprintf(&b, "  %s [label=%q];\n", id[n], n)
		}
		for _, class := range classes.Priority {
			if len(external[class]) == 0 {
				continue
			}
			fmt.Fprintf(&b, "  subgraph cluster_%s {\n    label=%q; style=dashed;\n", strings.ReplaceAll(class, "-", "_"), class)
			for _, n := range external[class] {
				fmt.Fprintf(&b, "    %s [label=%q, shape=ellipse];\n", id[n], n)
			}
			b.WriteString("  }\n")
		}
		for _, l := range m.Links {
			fmt.Fprintf(&b, "  %s -> %s [label=%q];\n", id[l.From], id[l.To], label(l))
		}
		b.WriteString("}\n")
	default:
		return "", fmt.Errorf("format %q: use mermaid or dot", format)
	}
	return b.String(), nil
}
