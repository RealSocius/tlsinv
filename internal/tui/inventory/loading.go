package inventory

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
)

type LoadedMsg struct {
	EdgesByServer  map[string][]topology.Edge
	ErrorsByServer map[string]error
}

type HandshakesMsg struct {
	EdgeKey    string
	Handshakes []store.Handshake
	Err        error
}

// loadRequest reads the processed edges of every server off the UI loop.
type loadRequest struct {
	classes topology.Classes
	servers []server.Server
}

// handshakesRequest fetches the handshakes behind one connection off the UI
// loop.
type handshakesRequest struct {
	owner *server.Server
	edge  topology.Edge
}

// Load reads the processed edges of every server.
func Load(classes topology.Classes, configured []server.Server) tea.Cmd {
	request := loadRequest{classes: classes, servers: slices.Clone(configured)}

	return request.load
}

func (request loadRequest) load() tea.Msg {
	loaded := LoadedMsg{EdgesByServer: map[string][]topology.Edge{}, ErrorsByServer: map[string]error{}}
	for i := range request.servers {
		loaded.EdgesByServer[request.servers[i].Name], loaded.ErrorsByServer[request.servers[i].Name] = store.Edges(request.classes, &request.servers[i])
	}

	return loaded
}

func (tab Tab) Loaded(message LoadedMsg) Tab {
	tab.edgesByServer, tab.errorsByServer, tab.loadedAt = message.EdgesByServer, message.ErrorsByServer, time.Now()

	return tab
}

// loadRecentHandshakes fetches the handshakes behind the selected connection.
func (tab Tab) loadRecentHandshakes(config *server.Config, hosts []topology.Host) tea.Cmd {
	_, item, ok := tab.selection(hosts)
	if !ok || item == nil || item.kind == itemHeading || item.edge.Live || item.edge.HandshakeKey() == tab.recentEdgeKey {
		return nil
	}

	owner, err := config.Server(item.edge.Server)
	if err != nil {
		return nil
	}

	return handshakesRequest{owner: owner, edge: item.edge}.load
}

func (request handshakesRequest) load() tea.Msg {
	handshakes, err := store.Handshakes(request.owner, request.edge.From, request.edge.To, request.edge.JA4)

	return HandshakesMsg{EdgeKey: request.edge.HandshakeKey(), Handshakes: handshakes, Err: err}
}

func (tab Tab) HandshakesLoaded(message HandshakesMsg) Tab {
	tab.recentHandshakes, tab.recentEdgeKey, tab.recentError = message.Handshakes, message.EdgeKey, message.Err

	return tab
}
