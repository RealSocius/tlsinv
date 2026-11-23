package model

import (
	"slices"
	"sort"
	"time"
)

const recentEventLimit = 8

// LiveEdge is an Edge seen live.
//
// Fields:
//   - Handshakes (of Edge): since the edge was first seen.
//   - InWindow: handshakes in the last Window.
//   - Recent: the newest recentEventLimit events.
//   - times: handshake times not yet out of the window.
//   - addresses: destination addresses seen, counted in Addresses.
type LiveEdge struct {
	Edge
	InWindow  int
	Recent    []LiveEvent
	times     []time.Time
	addresses map[string]bool
}

// NewLiveEdge starts a live edge with no handshakes counted yet.
func NewLiveEdge(edge Edge) *LiveEdge {
	return &LiveEdge{Edge: edge, addresses: map[string]bool{}}
}

// Count adds one handshake to the edge.
func (liveEdge *LiveEdge) Count(event LiveEvent) {
	liveEdge.Handshakes++
	if event.Time.After(liveEdge.Last) {
		liveEdge.Last = event.Time
	}

	liveEdge.times = append(liveEdge.times, event.Time)
	liveEdge.Recent = append(liveEdge.Recent, event)
	if len(liveEdge.Recent) > recentEventLimit {
		liveEdge.Recent = liveEdge.Recent[len(liveEdge.Recent)-recentEventLimit:]
	}

	if !liveEdge.addresses[event.To] {
		liveEdge.addresses[event.To] = true
		liveEdge.Addresses++
	}
}

// KeepWindow drops the handshake times older than window and counts the rest
// in InWindow.
func (liveEdge *LiveEdge) KeepWindow(now time.Time, window time.Duration) {
	liveEdge.times = slices.DeleteFunc(liveEdge.times, func(handshakeTime time.Time) bool { return now.Sub(handshakeTime) > window })
	liveEdge.InWindow = len(liveEdge.times)
}

// Absorb adds another member's edge of the same call.
func (liveEdge *LiveEdge) Absorb(memberEdge LiveEdge) {
	liveEdge.Handshakes += memberEdge.Handshakes
	liveEdge.InWindow += memberEdge.InWindow
	liveEdge.Recent = append(liveEdge.Recent, memberEdge.Recent...)
	if memberEdge.Last.After(liveEdge.Last) {
		liveEdge.Last = memberEdge.Last
	}
	if memberEdge.First.Before(liveEdge.First) {
		liveEdge.First = memberEdge.First
	}
}

// KeepNewestRecent orders Recent by time and keeps the newest recentEventLimit.
func (liveEdge *LiveEdge) KeepNewestRecent() {
	recent := liveEdge.Recent
	sort.Slice(recent, func(left, right int) bool { return recent[left].Time.Before(recent[right].Time) })
	liveEdge.Recent = recent[max(0, len(recent)-recentEventLimit):]
}
