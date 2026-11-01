package kit

import (
	"fmt"
	"sort"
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

// Links folds edges into one link per host and target, in the edges' order.
func Links(edges []Edge) []Link {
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
			if !contains(l.Labels, p) {
				l.Labels = append(l.Labels, p)
			}
		}
	}
	out := make([]Link, 0, len(order))
	for _, k := range order {
		sort.Strings(byKey[k].Labels)
		out = append(out, *byKey[k])
	}
	return out
}

// Graph renders who calls whom as Mermaid or Graphviz DOT. Internal hosts
// are plain nodes; external destinations are grouped by class.
func Graph(cfg *Config, edges []Edge, format string) (string, error) {
	ls := Links(edges)
	id := map[string]string{}
	node := func(name string) string {
		if v, ok := id[name]; ok {
			return v
		}
		id[name] = fmt.Sprintf("n%d", len(id))
		return id[name]
	}
	external := map[string][]string{}
	var internal []string
	for _, l := range ls {
		for _, n := range []struct {
			name     string
			internal bool
		}{{l.From, true}, {l.To, l.Internal}} {
			if _, seen := id[n.name]; seen {
				continue
			}
			node(n.name)
			if n.internal {
				internal = append(internal, n.name)
			} else {
				external[l.Class] = append(external[l.Class], n.name)
			}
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
	case "mermaid":
		b.WriteString("flowchart LR\n")
		for _, n := range internal {
			fmt.Fprintf(&b, "  %s[%q]\n", id[n], n)
		}
		for _, class := range cfg.Priority() {
			if len(external[class]) == 0 {
				continue
			}
			fmt.Fprintf(&b, "  subgraph %s[%q]\n", strings.ReplaceAll(class, "-", "_"), class)
			for _, n := range external[class] {
				fmt.Fprintf(&b, "    %s([%q])\n", id[n], n)
			}
			b.WriteString("  end\n")
		}
		for _, l := range ls {
			fmt.Fprintf(&b, "  %s -->|%q| %s\n", id[l.From], label(l), id[l.To])
		}
	case "dot":
		b.WriteString("digraph tlsinv {\n  rankdir=LR;\n  node [shape=box];\n")
		for _, n := range internal {
			fmt.Fprintf(&b, "  %s [label=%q];\n", id[n], n)
		}
		for _, class := range cfg.Priority() {
			if len(external[class]) == 0 {
				continue
			}
			fmt.Fprintf(&b, "  subgraph cluster_%s {\n    label=%q; style=dashed;\n", strings.ReplaceAll(class, "-", "_"), class)
			for _, n := range external[class] {
				fmt.Fprintf(&b, "    %s [label=%q, shape=ellipse];\n", id[n], n)
			}
			b.WriteString("  }\n")
		}
		for _, l := range ls {
			fmt.Fprintf(&b, "  %s -> %s [label=%q];\n", id[l.From], id[l.To], label(l))
		}
		b.WriteString("}\n")
	default:
		return "", fmt.Errorf("format %q: use mermaid or dot", format)
	}
	return b.String(), nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
