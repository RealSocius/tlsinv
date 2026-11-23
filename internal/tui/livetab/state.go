// Package livetab is the Live tab: the handshakes of every recording run,
// seconds behind, folded into sources and their calls.
package livetab

import (
	"time"

	"github.com/RealSocius/tlsinv/internal/live"
	"github.com/RealSocius/tlsinv/internal/topology"
)

const (
	pollInterval = 5 * time.Second
	liveWindow   = time.Minute
)

// Tab is the Live tab: the handshakes of recording runs, seconds behind.
//
// Fields:
//   - focusedPane: sources, calls or detail, as in component.ListPane.
//   - readers: one per server, kept so each poll reads only what is new.
//   - generation: ticks and polls of an older generation are dropped.
type Tab struct {
	focusedPane    int
	selectedSource int
	selectedEdge   int
	readers        map[string]*live.Reader
	edges          *topology.LiveEdges
	pollError      error
	polledAt       time.Time
	generation     int
	paused         bool
}

func New() Tab {
	return Tab{readers: map[string]*live.Reader{}, edges: topology.NewLiveEdges(liveWindow)}
}

func (tab Tab) Edges() *topology.LiveEdges {
	return tab.edges
}

// ForgetServer drops the reader of a server removed from the config.
func (tab Tab) ForgetServer(serverName string) {
	delete(tab.readers, serverName)
}
