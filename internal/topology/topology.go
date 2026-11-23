// Package topology is who calls whom: edges, their classes and the models
// built from them. It does no I/O.
package topology

import (
	"time"

	"github.com/RealSocius/tlsinv/internal/topology/classify"
	"github.com/RealSocius/tlsinv/internal/topology/describe"
	"github.com/RealSocius/tlsinv/internal/topology/livetraffic"
	"github.com/RealSocius/tlsinv/internal/topology/model"
	"github.com/RealSocius/tlsinv/internal/topology/trafficmap"
)

const (
	NewWindow         = model.NewWindow
	ClassUnclassified = model.ClassUnclassified
	FormatMermaid     = trafficmap.FormatMermaid
)

// DefaultPriority lists the classes most important first.
var DefaultPriority = classify.DefaultPriority

// DefaultRules apply when the config names no rules.
var DefaultRules = classify.DefaultRules

type (
	Rule        = model.Rule
	Classes     = model.Classes
	Edge        = model.Edge
	Fingerprint = model.Fingerprint
	Host        = model.Host
	TrafficMap  = model.TrafficMap
	FanIn       = model.FanIn
	Destination = model.Destination
	LiveEvent   = model.LiveEvent
	LiveEdge    = model.LiveEdge
	Source      = model.Source
	LiveEdges   = livetraffic.LiveEdges
)

// Scope is the rule scope of a destination.
func Scope(internal bool) string { return model.Scope(internal) }

// Internal decides whether an address is ours: a host the server knows by
// name, or a private address.
func Internal(address string, known map[string]string) bool {
	return classify.Internal(address, known)
}

// SortEdges orders by class priority, then by name, so the order is the same
// on every refresh.
func SortEdges(classes Classes, edges []Edge) { classify.SortEdges(classes, edges) }

// ParseJA4 decodes JA4_a, e.g. t13d3112h2: TCP, TLS 1.3, SNI sent, 31 cipher
// suites, 12 extensions, ALPN h2. A malformed value decodes to zero fields.
func ParseJA4(ja4 string) Fingerprint { return describe.ParseJA4(ja4) }

// DescribeProcess returns a process name with its hint, if it has one.
func DescribeProcess(processName string) string { return describe.Process(processName) }

// NewMap folds edges into links and groups them by target.
func NewMap(edges []Edge) TrafficMap { return trafficmap.NewMap(edges) }

// Graph renders who calls whom as Mermaid or Graphviz DOT. Internal hosts
// are plain nodes; external destinations are grouped by class.
func Graph(classes Classes, trafficMap TrafficMap, format string) (string, error) {
	return trafficmap.Graph(classes, trafficMap, format)
}

// Hosts groups a server's edges by host: every caller and every internal
// target, sorted by name.
func Hosts(server string, edges []Edge) []Host { return trafficmap.Hosts(server, edges) }

// NewLiveEdges starts folding live handshakes, counting each edge over window.
func NewLiveEdges(window time.Duration) *LiveEdges { return livetraffic.NewLiveEdges(window) }

// Sources groups edges by calling host and folds identical hosts into fleets,
// sorted by name so rows stay where they are.
func Sources(edges []LiveEdge) []Source { return livetraffic.Sources(edges) }

// MergeLive adds the live edges that a server's processed edges lack. A new
// connection then shows within seconds, until its run is processed.
func MergeLive(classes Classes, processed []Edge, live []LiveEdge) []Edge {
	return livetraffic.MergeLive(classes, processed, live)
}
