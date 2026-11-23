package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/tui/servers"
)

// updateServerForm passes the message to the new-server form; once saved,
// the new server is selected and runs and inventory are read again.
func (model Model) updateServerForm(message tea.Msg) (tea.Model, tea.Cmd) {
	form, command, state := model.newServer.Update(message, model.config, &model.statusLine)
	switch state {
	case servers.FormClosed:
		model.newServer = nil
		return model, nil
	case servers.FormSaved:
		model.newServer = nil
		model.servers = model.servers.SelectServer(len(model.config.Servers) - 1)
		return model, tea.Batch(model.loadRuns(), model.loadInventory())
	}

	model.newServer = &form

	return model, command
}

// updateHostNameForm passes the message to the host name form; once saved,
// the inventory is read again.
func (model Model) updateHostNameForm(message tea.Msg) (tea.Model, tea.Cmd) {
	form, command, state := model.hostName.Update(message, model.config, &model.statusLine)
	switch state {
	case servers.FormClosed:
		model.hostName = nil
		return model, nil
	case servers.FormSaved:
		model.hostName = nil
		return model, model.loadInventory()
	}

	model.hostName = &form

	return model, command
}
