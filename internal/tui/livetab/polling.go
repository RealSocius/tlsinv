package livetab

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/live"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui/component"
)

type PollMsg struct {
	generation int
	Events     []topology.LiveEvent
	Err        error
}

type FeedTickMsg struct{ generation int }

// pollRequest polls the readers of every server off the UI loop.
type pollRequest struct {
	generation int
	readers    []*live.Reader
}

// Poll reads the new live events of every server; errors are joined so one
// unreachable server does not hide the others.
func (tab Tab) Poll(configured []server.Server) tea.Cmd {
	request := pollRequest{generation: tab.generation}
	for _, listed := range configured {
		reader, ok := tab.readers[listed.Name]
		if !ok {
			reader = live.NewReader(listed)
			tab.readers[listed.Name] = reader
		}
		request.readers = append(request.readers, reader)
	}

	return request.poll
}

func (request pollRequest) poll() tea.Msg {
	var events []topology.LiveEvent
	var failures []string
	for _, reader := range request.readers {
		polled, err := reader.Poll()
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		events = append(events, polled...)
	}

	var err error
	if len(failures) > 0 {
		err = fmt.Errorf("%s", strings.Join(failures, "; "))
	}

	return PollMsg{generation: request.generation, Events: events, Err: err}
}

func (tab Tab) FeedTick() tea.Cmd {
	return component.Tick(pollInterval, FeedTickMsg{tab.generation})
}

// FeedTicked polls again unless the tick is of an older generation; while
// paused it only keeps ticking.
func (tab Tab) FeedTicked(message FeedTickMsg, configured []server.Server) tea.Cmd {
	if message.generation != tab.generation {
		return nil
	}

	if tab.paused {
		return component.Tick(pollInterval, FeedTickMsg{message.generation})
	}

	return tea.Batch(tab.Poll(configured), component.Tick(pollInterval, FeedTickMsg{message.generation}))
}

// Polled folds the polled events in, unless they are of an older generation.
func (tab Tab) Polled(message PollMsg, classes topology.Classes) Tab {
	if message.generation == tab.generation {
		tab.pollError, tab.polledAt = message.Err, time.Now()
		tab.edges.Add(classes, message.Events, tab.polledAt)
	}

	return tab
}
