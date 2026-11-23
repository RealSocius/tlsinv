package trafficmap

// graphNotation is how one graph language writes each part of a graph.
//
// Fields:
//   - internalNode, externalNode: format of identifier and name.
//   - groupStart: format of class identifier and class.
//   - link: format of source identifier, target identifier and label; indexed
//     verbs let each language put the label where it belongs.
type graphNotation struct {
	header       string
	internalNode string
	groupStart   string
	externalNode string
	groupEnd     string
	link         string
	footer       string
}

var graphNotations = map[string]graphNotation{
	FormatMermaid: {
		header:       "flowchart LR\n",
		internalNode: "  %s[%q]\n",
		groupStart:   "  subgraph %s[%q]\n",
		externalNode: "    %s([%q])\n",
		groupEnd:     "  end\n",
		link:         "  %[1]s -->|%[3]q| %[2]s\n",
	},
	FormatDot: {
		header:       "digraph tlsinv {\n  rankdir=LR;\n  node [shape=box];\n",
		internalNode: "  %s [label=%q];\n",
		groupStart:   "  subgraph cluster_%s {\n    label=%q; style=dashed;\n",
		externalNode: "    %s [label=%q, shape=ellipse];\n",
		groupEnd:     "  }\n",
		link:         "  %s -> %s [label=%q];\n",
		footer:       "}\n",
	},
}
