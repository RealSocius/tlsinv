// Package inventory is the Inventory tab: the hosts of every server, their
// connections and the detail of one, from processed runs and live data.
package inventory

import (
	"time"

	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
)

type itemKind int

const (
	itemHeading itemKind = iota
	itemIn
	itemOut
)

// Tab is the Inventory tab: hosts, their connections, detail.
//
// Fields:
//   - focusedPane: hosts, connections or detail, as in component.ListPane.
//   - live: merge live edges in and sync each server every rotation.
//   - liveGeneration: bumped when live is switched, so ticks of the old
//     setting are dropped.
//   - refreshing: the server being synced or processed, one at a time;
//     refreshed and refreshErrors are per server.
//   - recentHandshakes: the handshakes of the connection recentEdgeKey.
type Tab struct {
	edgesByServer    map[string][]topology.Edge
	errorsByServer   map[string]error
	focusedPane      int
	selectedHost     int
	selectedItem     int
	filter           string
	filtering        bool
	live             bool
	liveGeneration   int
	loadedAt         time.Time
	refreshing       string
	refreshed        map[string]time.Time
	refreshErrors    map[string]error
	recentHandshakes []store.Handshake
	recentEdgeKey    string
	recentError      error
}

// inventoryItem is one row of the connections pane: a class heading, an
// incoming or an outgoing connection.
type inventoryItem struct {
	kind  itemKind
	title string
	edge  topology.Edge
}

// Request is what a key on the tab asks of the root model: HostToName is the
// host r was pressed on.
type Request struct {
	HostToName *topology.Host
}

func New() Tab {
	return Tab{
		edgesByServer:  map[string][]topology.Edge{},
		errorsByServer: map[string]error{},
		live:           true,
		refreshed:      map[string]time.Time{},
		refreshErrors:  map[string]error{},
	}
}

func (tab Tab) Filtering() bool {
	return tab.filtering
}

// Live is whether live edges are merged in and servers synced.
func (tab Tab) Live() bool {
	return tab.live
}

func (tab Tab) ProcessedEdges() map[string][]topology.Edge {
	return tab.edgesByServer
}
