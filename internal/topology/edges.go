package topology

import (
	"sort"
	"strings"
	"time"
)

// Edge is every handshake from one host to one destination with one
// fingerprint, judged by the configured classification.
type Edge struct {
	Server     string      `json:"server"`
	From       string      `json:"from"`
	FromName   string      `json:"from_name"`
	To         string      `json:"to"`
	ToName     string      `json:"to_name"`
	SNI        string      `json:"sni"`
	Addresses  int         `json:"addresses"`
	JA4        string      `json:"ja4"`
	Client     Fingerprint `json:"client"`
	Processes  []string    `json:"processes"`
	Handshakes int         `json:"handshakes"`
	First      time.Time   `json:"first"`
	Last       time.Time   `json:"last"`
	Internal   bool        `json:"internal"`
	Class      string      `json:"class"`
	New        bool        `json:"new"`
	// Live marks an edge seen live but not yet in a processed run.
	Live bool `json:"live"`
}

// ClassOf is the class an edge is shown under: new edges first, whatever
// they would otherwise be.
func (e Edge) ClassOf() string {
	if e.New {
		return ClassNew
	}
	return e.Class
}

// SortEdges orders by class priority, then by name, so the order is the same
// on every refresh.
func SortEdges(classes Classes, edges []Edge) {
	sort.SliceStable(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		if ra, rb := classes.RankOf(a.ClassOf()), classes.RankOf(b.ClassOf()); ra != rb {
			return ra < rb
		}
		if a.FromName != b.FromName {
			return a.FromName < b.FromName
		}
		if a.Target() != b.Target() {
			return a.Target() < b.Target()
		}
		if a.JA4 != b.JA4 {
			return a.JA4 < b.JA4
		}
		return a.To < b.To
	})
}

// Target is how the destination reads: its name if we know it, else the
// server name the client asked for, else the address.
func (e Edge) Target() string {
	switch {
	case e.ToName != e.To:
		return e.ToName
	case e.SNI != "":
		return e.SNI
	default:
		return e.To
	}
}

// JA4a is the readable part of the fingerprint.
func (e Edge) JA4a() string { return strings.SplitN(e.JA4, "_", 2)[0] }

// callKey is what a host calls: the target with the fingerprint.
func (e Edge) callKey() string { return e.Target() + "\x00" + e.JA4 }
