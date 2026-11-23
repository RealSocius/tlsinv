package model

// Source is one calling host, or a fleet of hosts making exactly the same calls
// with the same fingerprints; Edges are summed over Members.
type Source struct {
	Name     string
	Members  []string
	Edges    []LiveEdge
	InWindow int
}
