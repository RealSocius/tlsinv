package model

// TrafficMap is who calls whom, folded into links.
//
// Fields:
//   - Nodes: every host and target once, as the links first name it.
//   - InternalFanIns: the links into each internal target.
//   - ExternalDestinations: the external targets of each class with their callers.
type TrafficMap struct {
	Links                []Link
	Nodes                []Node
	InternalFanIns       []FanIn
	ExternalDestinations map[string][]Destination
}

// Link is all edges between one host and one target, whatever fingerprint.
//
// Fields:
//   - Class: what the target is.
//   - New: the link appeared recently, a property of the connection, not of
//     the target.
//   - Labels: the calling processes, sorted.
type Link struct {
	From, To, Class string
	Internal, New   bool
	Handshakes      int
	Labels          []string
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
