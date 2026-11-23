// Package livetraffic folds live handshakes into edges, groups them into
// sources and fleets, and merges them with processed edges.
package livetraffic

import (
	"fmt"
	"slices"
	"time"

	"github.com/RealSocius/tlsinv/internal/topology/classify"
	"github.com/RealSocius/tlsinv/internal/topology/model"
)

// LiveEdges folds live handshakes into edges for as long as it is kept.
//
// Rules:
//   - An edge, once seen, stays, so the order does not change with every poll.
//   - Each edge counts what fell in the last Window.
//   - Only the newest events of an edge are kept, so a busy bridge costs
//     memory per edge, not per handshake.
//
// Fields:
//   - seen: when each connection tuple was first seen, to count it once.
//   - edges: by Edge.HostCallKey.
type LiveEdges struct {
	Window time.Duration
	seen   map[string]time.Time
	edges  map[string]*model.LiveEdge
}

func NewLiveEdges(window time.Duration) *LiveEdges {
	return &LiveEdges{Window: window, seen: map[string]time.Time{}, edges: map[string]*model.LiveEdge{}}
}

// Add folds events in. A connection between two hosts that both run a sensor
// is seen by both and counted once.
func (live *LiveEdges) Add(classes model.Classes, events []model.LiveEvent, now time.Time) {
	for _, event := range events {
		if live.alreadySeen(event) {
			continue
		}

		live.edgeOf(classes, event).Count(event)
	}

	live.forgetTuples(now)
}

// alreadySeen reports whether the event's connection tuple was counted
// before, and marks it counted.
func (live *LiveEdges) alreadySeen(event model.LiveEvent) bool {
	tuple := fmt.Sprintf("%s:%d>%s:%d", event.From, event.FromPort, event.To, event.Port)
	if _, seen := live.seen[tuple]; seen {
		return true
	}

	live.seen[tuple] = event.Time

	return false
}

// edgeOf returns the event's edge, starting it when the event is its first.
func (live *LiveEdges) edgeOf(classes model.Classes, event model.LiveEvent) *model.LiveEdge {
	key := eventEdge(event).HostCallKey()
	if liveEdge, ok := live.edges[key]; ok {
		return liveEdge
	}

	liveEdge := newLiveEdge(classes, event)
	live.edges[key] = liveEdge

	return liveEdge
}

// newLiveEdge starts an edge at its first event, without counting it yet.
func newLiveEdge(classes model.Classes, event model.LiveEvent) *model.LiveEdge {
	internal := event.ToName != event.To || classify.Internal(event.To, nil)

	return model.NewLiveEdge(model.Edge{
		Server:   event.Server,
		Live:     true,
		From:     event.From,
		FromName: event.FromName,
		To:       event.To,
		ToName:   event.ToName,
		SNI:      event.SNI,
		JA4:      event.JA4,
		Client:   event.Client,
		Internal: internal,
		Class:    classes.Classify(internal, event.SNI),
		First:    event.Time,
	})
}

// forgetTuples drops connection tuples first seen more than two windows ago.
func (live *LiveEdges) forgetTuples(now time.Time) {
	for tuple, seenAt := range live.seen {
		if now.Sub(seenAt) > 2*live.Window {
			delete(live.seen, tuple)
		}
	}
}

// Edges returns every edge, most important class first, with InWindow
// counted up to now.
func (live *LiveEdges) Edges(classes model.Classes, now time.Time) []model.LiveEdge {
	edges := make([]model.LiveEdge, 0, len(live.edges))
	for _, liveEdge := range live.edges {
		liveEdge.KeepWindow(now, live.Window)
		edges = append(edges, *liveEdge)
	}
	slices.SortStableFunc(edges, func(left, right model.LiveEdge) int { return classify.CompareEdges(classes, left.Edge, right.Edge) })

	return edges
}

// eventEdge is the part of an edge an event names, so live and processed
// connections are keyed alike.
func eventEdge(event model.LiveEvent) model.Edge {
	return model.Edge{Server: event.Server, FromName: event.FromName, To: event.To, ToName: event.ToName, SNI: event.SNI, JA4: event.JA4}
}
