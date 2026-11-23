package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/tui/inventory"
	"github.com/RealSocius/tlsinv/internal/tui/servers"
)

// key routes a key press: quit first, then an open overlay, then the
// global keys, then the active tab.
func (model Model) key(keyPress tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if keyPress.String() == "ctrl+c" {
		return model, tea.Quit
	}

	switch {
	case model.newServer != nil:
		return model.updateServerForm(keyPress)
	case model.hostName != nil:
		return model.updateHostNameForm(keyPress)
	case model.showingHelp:
		model.showingHelp = false
		return model, nil
	case model.showingOutput:
		model.showingOutput = false
		return model, nil
	case model.activeTab == tabInventory && model.inventory.Filtering():
		model.inventory = model.inventory.FilterKey(keyPress)
		return model, nil
	}

	return model.globalKey(keyPress.String())
}

// globalKey handles the keys of every tab: quit, help, output, tab switch.
func (model Model) globalKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q":
		return model, tea.Quit
	case "?":
		model.showingHelp = true
		return model, nil
	case "o":
		model.showingOutput = model.lastOutput != ""
		return model, nil
	case "tab":
		model.activeTab = (model.activeTab + 1) % tab(len(tabNames))
		return model, nil
	case "shift+tab":
		model.activeTab = (model.activeTab + tab(len(tabNames)) - 1) % tab(len(tabNames))
		return model, nil
	}

	return model.tabKey(key)
}

func (model Model) tabKey(key string) (tea.Model, tea.Cmd) {
	switch model.activeTab {
	case tabServers:
		return model.serversKey(key)
	case tabLive:
		model.live = model.live.Key(key)
		return model, nil
	case tabMap:
		model.trafficMap = model.trafficMap.Key(key)
		return model, nil
	}

	return model.inventoryKey(key)
}

// serversKey passes the key to the Servers tab and does what it asks for
// beyond the tab.
func (model Model) serversKey(key string) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	var request servers.Request
	model.servers, command, request = model.servers.Key(key, model.config, &model.statusLine)

	if request.OpenServerForm {
		form := servers.NewServerForm()
		model.newServer = &form
		return model, form.FocusActiveField()
	}

	if request.RemovedServer != "" {
		model.live.ForgetServer(request.RemovedServer)
	}

	if request.Reload {
		return model, tea.Batch(model.loadRuns(), model.loadInventory())
	}

	return model, command
}

// inventoryKey passes the key to the Inventory tab and opens the host name
// form when it asks for it.
func (model Model) inventoryKey(key string) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	var request inventory.Request
	model.inventory, command, request = model.inventory.Key(key, model.config, model.live.Edges(), &model.statusLine)

	if request.HostToName != nil {
		form := servers.NewHostNameForm(request.HostToName.Server, request.HostToName.IP, request.HostToName.Name)
		model.hostName = &form
		return model, form.Focus()
	}

	return model, command
}
