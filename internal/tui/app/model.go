// Package app is the root model of the terminal UI.
package app

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/internal/tui/inventory"
	"github.com/RealSocius/tlsinv/internal/tui/livetab"
	"github.com/RealSocius/tlsinv/internal/tui/servers"
	"github.com/RealSocius/tlsinv/internal/tui/topomap"
)

type tab int

const (
	tabServers tab = iota
	tabInventory
	tabLive
	tabMap
)

var tabNames = []string{"Servers", "Inventory", "Live", "Map"}

// Model is the whole UI state; every tab keeps its own part.
//
// Fields:
//   - newServer, hostName: the open form, if any; it takes every key.
//   - lastOutput: what the last long operation printed, shown with o.
type Model struct {
	config        *server.Config
	width, height int
	activeTab     tab
	servers       servers.Tab
	inventory     inventory.Tab
	live          livetab.Tab
	trafficMap    topomap.Tab
	newServer     *servers.ServerForm
	hostName      *servers.HostNameForm
	showingHelp   bool
	statusLine    component.StatusLine
	lastOutput    string
	showingOutput bool
}

func New(config *server.Config) Model {
	return Model{
		config:     config,
		statusLine: component.NewStatusLine(),
		inventory:  inventory.New(),
		live:       livetab.New(),
	}
}

func (model Model) Init() tea.Cmd {
	_, refresh := model.inventory.RefreshDue(model.config)

	return tea.Batch(
		model.statusLine.Tick,
		model.loadRuns(),
		model.loadInventory(),
		model.live.Poll(model.config.Servers),
		model.live.FeedTick(),
		model.inventory.LiveTick(),
		refresh,
	)
}

func (model Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		model.width, model.height = message.Width, message.Height
		return model, nil
	case spinner.TickMsg:
		command := model.statusLine.Spin(message)
		return model, command
	case component.OperationDoneMsg:
		return model.operationDone(message)
	case servers.RunsMsg:
		model.servers = model.servers.RunsLoaded(message)
		return model, nil
	case inventory.LoadedMsg:
		model.inventory = model.inventory.Loaded(message)
		return model, nil
	case inventory.HandshakesMsg:
		model.inventory = model.inventory.HandshakesLoaded(message)
		return model, nil
	case inventory.LiveTickMsg:
		var command tea.Cmd
		model.inventory, command = model.inventory.LiveTicked(message, model.config)
		return model, command
	case inventory.RefreshMsg:
		return model.refreshFinished(message)
	case livetab.FeedTickMsg:
		return model, model.live.FeedTicked(message, model.config.Servers)
	case livetab.PollMsg:
		model.live = model.live.Polled(message, model.config.Classes())
		return model, nil
	case tea.KeyPressMsg:
		return model.key(message)
	}

	if model.newServer != nil {
		return model.updateServerForm(message)
	}
	if model.hostName != nil {
		return model.updateHostNameForm(message)
	}

	return model, nil
}

// operationDone reports the finished operation and reloads what it changed.
func (model Model) operationDone(message component.OperationDoneMsg) (tea.Model, tea.Cmd) {
	model.statusLine.Finish(message)
	model.lastOutput = message.CommandOutput

	if message.Reload {
		return model, tea.Batch(model.loadRuns(), model.loadInventory())
	}

	return model, nil
}

// refreshFinished records the refresh of one server, starts the next one due
// and reloads what the refresh changed.
func (model Model) refreshFinished(message inventory.RefreshMsg) (tea.Model, tea.Cmd) {
	var refresh tea.Cmd
	model.inventory, refresh = model.inventory.RefreshFinished(message, model.config)

	return model, tea.Batch(model.loadInventory(), model.loadRuns(), refresh)
}

func (model Model) loadRuns() tea.Cmd {
	return model.servers.LoadRuns(model.config.Servers)
}

func (model Model) loadInventory() tea.Cmd {
	return inventory.Load(model.config.Classes(), model.config.Servers)
}
