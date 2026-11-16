package topology

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// LiveEvent is one handshake from a sensor's live Zeek, seconds after it
// happened. It is for watching, not for evaluation: only the pcaps are sealed.
type LiveEvent struct {
	Time     time.Time   `json:"time"`
	Server   string      `json:"server"`
	From     string      `json:"from"`
	FromPort int         `json:"from_port"`
	FromName string      `json:"from_name"`
	To       string      `json:"to"`
	ToName   string      `json:"to_name"`
	Port     int         `json:"port"`
	SNI      string      `json:"sni"`
	JA4      string      `json:"ja4"`
	Client   Fingerprint `json:"client"`
}

// LiveEdges folds live handshakes into edges for as long as it is kept: an
// edge, once seen, stays, so the order does not change with every poll, and
// counts what fell in the last Window. Only the newest events of an edge are
// kept, so a busy bridge costs memory per edge, not per handshake.
type LiveEdges struct {
	Window time.Duration
	seen   map[string]time.Time
	edges  map[string]*LiveEdge
}

// LiveEdge is an Edge seen live. Handshakes counts since the edge was first
// seen, InWindow the last Window.
type LiveEdge struct {
	Edge
	InWindow  int
	Recent    []LiveEvent
	times     []time.Time
	addresses map[string]bool
}

const liveRecent = 8

func NewLiveEdges(window time.Duration) *LiveEdges {
	return &LiveEdges{Window: window, seen: map[string]time.Time{}, edges: map[string]*LiveEdge{}}
}

// Add folds events in. A connection between two hosts that both run a sensor
// is seen by both and counted once.
func (l *LiveEdges) Add(classes Classes, events []LiveEvent, now time.Time) {
	for _, e := range events {
		tuple := fmt.Sprintf("%s:%d>%s:%d", e.From, e.FromPort, e.To, e.Port)
		if _, dup := l.seen[tuple]; dup {
			continue
		}
		l.seen[tuple] = e.Time
		key := liveKey(e.Server, e.FromName, liveTarget(e), e.JA4)
		le, ok := l.edges[key]
		if !ok {
			internal := e.ToName != e.To || Internal(e.To, nil)
			le = &LiveEdge{Edge: Edge{Server: e.Server, Live: true, From: e.From, FromName: e.FromName, To: e.To, ToName: e.ToName, SNI: e.SNI,
				JA4: e.JA4, Client: e.Client, Internal: internal, Class: classes.Classify(internal, e.SNI), First: e.Time},
				addresses: map[string]bool{}}
			l.edges[key] = le
		}
		le.Handshakes++
		if e.Time.After(le.Last) {
			le.Last = e.Time
		}
		le.times = append(le.times, e.Time)
		le.Recent = append(le.Recent, e)
		if len(le.Recent) > liveRecent {
			le.Recent = le.Recent[len(le.Recent)-liveRecent:]
		}
		if !le.addresses[e.To] {
			le.addresses[e.To] = true
			le.Addresses++
		}
	}
	for tuple, t := range l.seen {
		if now.Sub(t) > 2*l.Window {
			delete(l.seen, tuple)
		}
	}
}

// Edges returns every edge, most important class first, with InWindow
// counted up to now.
func (l *LiveEdges) Edges(classes Classes, now time.Time) []LiveEdge {
	byKey := map[string]LiveEdge{}
	all := make([]Edge, 0, len(l.edges))
	for key, le := range l.edges {
		keep := le.times[:0]
		for _, t := range le.times {
			if now.Sub(t) <= l.Window {
				keep = append(keep, t)
			}
		}
		le.times, le.InWindow = keep, len(keep)
		byKey[key] = *le
		all = append(all, le.Edge)
	}
	SortEdges(classes, all)
	out := make([]LiveEdge, 0, len(all))
	for _, e := range all {
		out = append(out, byKey[liveKey(e.Server, e.FromName, e.Target(), e.JA4)])
	}
	return out
}

// MergeLive adds to a server's processed edges the live ones they do not have
// yet, so the inventory shows a new connection within seconds and its
// processed row replaces it once the run is processed.
func MergeLive(classes Classes, processed []Edge, live []LiveEdge) []Edge {
	have := map[string]bool{}
	for _, e := range processed {
		have[e.From+"\x00"+e.callKey()] = true
	}
	merged := append([]Edge(nil), processed...)
	for _, e := range live {
		if !have[e.From+"\x00"+e.callKey()] {
			merged = append(merged, e.Edge)
		}
	}
	SortEdges(classes, merged)
	return merged
}

func liveKey(server, fromName, target, ja4 string) string {
	return server + "\x00" + fromName + "\x00" + target + "\x00" + ja4
}

// liveTarget is the destination as Edge.Target reads it, so live and
// processed connections are keyed alike.
func liveTarget(e LiveEvent) string {
	switch {
	case e.ToName != e.To:
		return e.ToName
	case e.SNI != "":
		return e.SNI
	default:
		return e.To
	}
}

// Source is one calling host, or a fleet: hosts that make exactly the same
// calls with the same fingerprints, such as many machines of one image.
// Its Edges are per target and fingerprint, summed over Members.
type Source struct {
	Name     string
	Members  []string
	Edges    []LiveEdge
	InWindow int
}

// Sources groups edges by calling host and folds identical hosts into fleets,
// sorted by name so rows stay where they are.
func Sources(edges []LiveEdge) []Source {
	byHost := map[string][]LiveEdge{}
	for _, e := range edges {
		byHost[e.FromName] = append(byHost[e.FromName], e)
	}
	bySignature := map[string][]string{}
	for host, es := range byHost {
		calls := make([]string, 0, len(es))
		for _, e := range es {
			calls = append(calls, e.callKey())
		}
		slices.Sort(calls)
		signature := strings.Join(calls, "\x01")
		bySignature[signature] = append(bySignature[signature], host)
	}
	var sources []Source
	for _, members := range bySignature {
		slices.Sort(members)
		s := Source{Name: fleetName(members), Members: members}
		merged := map[string]int{}
		for _, host := range members {
			for _, e := range byHost[host] {
				s.InWindow += e.InWindow
				k := e.callKey()
				i, ok := merged[k]
				if !ok {
					merged[k] = len(s.Edges)
					s.Edges = append(s.Edges, e)
					continue
				}
				m := &s.Edges[i]
				m.Handshakes += e.Handshakes
				m.InWindow += e.InWindow
				m.Recent = append(m.Recent, e.Recent...)
				if e.Last.After(m.Last) {
					m.Last = e.Last
				}
				if e.First.Before(m.First) {
					m.First = e.First
				}
			}
		}
		for i := range s.Edges {
			r := s.Edges[i].Recent
			sort.Slice(r, func(a, b int) bool { return r[a].Time.Before(r[b].Time) })
			s.Edges[i].Recent = r[max(0, len(r)-liveRecent):]
		}
		sources = append(sources, s)
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Name < sources[j].Name })
	return sources
}

// fleetName is the members' common prefix with a star, such as
// "web-* (22)", or the first member and how many more.
func fleetName(members []string) string {
	if len(members) == 1 {
		return members[0]
	}
	prefix := members[0]
	for _, m := range members[1:] {
		for !strings.HasPrefix(m, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	if len(prefix) < 3 {
		return fmt.Sprintf("%s +%d", members[0], len(members)-1)
	}
	return fmt.Sprintf("%s* (%d)", prefix, len(members))
}
