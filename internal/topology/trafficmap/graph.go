package trafficmap

import (
	"fmt"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

const (
	FormatMermaid = "mermaid"
	FormatDot     = "dot"
)

// graphNodes is a map's nodes as a graph draws them.
//
// Fields:
//   - identifiers: node identifier by name, in the order the map names the nodes.
//   - internal: internal hosts, drawn as plain nodes.
//   - external: external targets by class, drawn in one group per class.
type graphNodes struct {
	identifiers map[string]string
	internal    []string
	external    map[string][]string
}

// Graph renders who calls whom as Mermaid or Graphviz DOT.
func Graph(classes model.Classes, trafficMap model.TrafficMap, format string) (string, error) {
	notation, ok := graphNotations[format]
	if !ok {
		return "", fmt.Errorf("format %q: use mermaid or dot", format)
	}

	var graph strings.Builder
	writeGraph(&graph, notation, classes.Priority, nodesOf(trafficMap), trafficMap.Links)

	return graph.String(), nil
}

func nodesOf(trafficMap model.TrafficMap) graphNodes {
	nodes := graphNodes{identifiers: map[string]string{}, external: map[string][]string{}}
	for i, node := range trafficMap.Nodes {
		nodes.identifiers[node.Name] = fmt.Sprintf("n%d", i)
		if node.Internal {
			nodes.internal = append(nodes.internal, node.Name)
		} else {
			nodes.external[node.Class] = append(nodes.external[node.Class], node.Name)
		}
	}

	return nodes
}

// writeGraph draws internal hosts, then one group per class in priority
// order, then the links.
func writeGraph(
	graph *strings.Builder,
	notation graphNotation,
	priority []string,
	nodes graphNodes,
	links []model.Link,
) {
	graph.WriteString(notation.header)
	for _, name := range nodes.internal {
		fmt.Fprintf(graph, notation.internalNode, nodes.identifiers[name], name)
	}

	for _, class := range priority {
		if len(nodes.external[class]) == 0 {
			continue
		}

		writeGroup(graph, notation, class, nodes)
	}

	for _, link := range links {
		fmt.Fprintf(graph, notation.link, nodes.identifiers[link.From], nodes.identifiers[link.To], linkLabel(link))
	}
	graph.WriteString(notation.footer)
}

// writeGroup draws the external targets of one class as a group.
func writeGroup(graph *strings.Builder, notation graphNotation, class string, nodes graphNodes) {
	fmt.Fprintf(graph, notation.groupStart, graphIdentifier(class), class)
	for _, name := range nodes.external[class] {
		fmt.Fprintf(graph, notation.externalNode, nodes.identifiers[name], name)
	}
	graph.WriteString(notation.groupEnd)
}

// graphIdentifier turns a class into a Mermaid or DOT identifier.
func graphIdentifier(class string) string { return strings.ReplaceAll(class, "-", "_") }

// linkLabel reads like "new · apt+curl 12×".
func linkLabel(link model.Link) string {
	label := fmt.Sprintf("%d×", link.Handshakes)
	if len(link.Labels) > 0 {
		label = strings.Join(link.Labels, "+") + " " + label
	}
	if link.New {
		label = "new · " + label
	}

	return label
}
