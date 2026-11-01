package kit

import (
	"fmt"
	"sort"
	"strings"
)

// link is all edges between one host and one target, whatever fingerprint.
type link struct {
	from, to, class string
	internal        bool
	handshakes      int
	labels          []string
}

func links(edges []Edge) []link {
	byKey := map[string]*link{}
	var order []string
	for _, e := range edges {
		k := e.FromName + "\x00" + e.Target()
		l, ok := byKey[k]
		if !ok {
			l = &link{from: e.FromName, to: e.Target(), class: e.ClassOf(), internal: e.Internal}
			byKey[k] = l
			order = append(order, k)
		}
		l.handshakes += e.Handshakes
		for _, p := range e.Processes {
			if !contains(l.labels, p) {
				l.labels = append(l.labels, p)
			}
		}
	}
	out := make([]link, 0, len(order))
	for _, k := range order {
		sort.Strings(byKey[k].labels)
		out = append(out, *byKey[k])
	}
	return out
}

// Graph renders who calls whom as Mermaid or Graphviz DOT. Internal hosts
// are plain nodes; external destinations are grouped by class.
func Graph(cfg *Config, edges []Edge, format string) (string, error) {
	ls := links(edges)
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
		}{{l.from, true}, {l.to, l.internal}} {
			if _, seen := id[n.name]; seen {
				continue
			}
			node(n.name)
			if n.internal {
				internal = append(internal, n.name)
			} else {
				external[l.class] = append(external[l.class], n.name)
			}
		}
	}
	label := func(l link) string {
		if len(l.labels) > 0 {
			return fmt.Sprintf("%s %d×", strings.Join(l.labels, "+"), l.handshakes)
		}
		return fmt.Sprintf("%d×", l.handshakes)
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
			fmt.Fprintf(&b, "  %s -->|%q| %s\n", id[l.from], label(l), id[l.to])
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
			fmt.Fprintf(&b, "  %s -> %s [label=%q];\n", id[l.from], id[l.to], label(l))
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
