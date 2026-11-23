package inventory

import (
	"io"
	"time"

	tea "charm.land/bubbletea/v2"

	capturemodel "github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

const liveReloadInterval = time.Minute

type LiveTickMsg struct{ generation int }

type RefreshMsg struct {
	ServerName string
	Err        error
}

// refreshRequest brings one server up to date off the UI loop.
type refreshRequest struct {
	config *server.Config
	due    server.Server
}

// LiveTick reloads the inventory once a minute while live is on.
func (tab Tab) LiveTick() tea.Cmd {
	return component.Tick(liveReloadInterval, LiveTickMsg{tab.liveGeneration})
}

// LiveTicked reloads and starts the next refresh while live is on and the
// tick is of the current generation.
func (tab Tab) LiveTicked(message LiveTickMsg, config *server.Config) (Tab, tea.Cmd) {
	if !tab.live || message.generation != tab.liveGeneration {
		return tab, nil
	}

	refreshing, refresh := tab.RefreshDue(config)

	return refreshing, tea.Batch(Load(config.Classes(), config.Servers), component.Tick(liveReloadInterval, LiveTickMsg{message.generation}), refresh)
}

// RefreshFinished records the refresh of one server and starts the next one
// due; the caller reloads what the refresh changed.
func (tab Tab) RefreshFinished(message RefreshMsg, config *server.Config) (Tab, tea.Cmd) {
	tab.refreshing = ""
	tab.refreshed[message.ServerName], tab.refreshErrors[message.ServerName] = time.Now(), message.Err

	return tab.RefreshDue(config)
}

// RefreshDue starts bringing the next server up to date whose last refresh is
// a rotation old: by then its sensor has closed new files.
func (tab Tab) RefreshDue(config *server.Config) (Tab, tea.Cmd) {
	if !tab.live || tab.refreshing != "" {
		return tab, nil
	}

	for i := range config.Servers {
		due := config.Servers[i]
		rotate, err := time.ParseDuration(due.Capture.Rotate)
		if err != nil {
			rotate = capturemodel.DefaultRotate
		}
		if time.Since(tab.refreshed[due.Name]) < rotate {
			continue
		}

		tab.refreshing = due.Name
		return tab, refreshRequest{config: config, due: due}.refresh
	}

	return tab, nil
}

func (request refreshRequest) refresh() tea.Msg {
	return RefreshMsg{ServerName: request.due.Name, Err: pipeline.Refresh(request.config, &request.due, io.Discard)}
}

// toggleLive switches live on and off; switching it on reloads at once and
// starts the ticks of the new generation.
func (tab Tab) toggleLive(config *server.Config, statusLine *component.StatusLine) (Tab, tea.Cmd) {
	tab.live = !tab.live
	tab.liveGeneration++
	if !tab.live {
		statusLine.ReplaceStatus("live off: processed runs only")
		return tab, nil
	}

	statusLine.Report("live: live connections plus a sync every rotation")
	refreshing, refresh := tab.RefreshDue(config)

	return refreshing, tea.Batch(Load(config.Classes(), config.Servers), component.Tick(liveReloadInterval, LiveTickMsg{refreshing.liveGeneration}), refresh)
}
