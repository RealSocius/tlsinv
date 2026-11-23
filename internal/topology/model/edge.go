package model

import (
	"strings"
	"time"
)

// Edge is every handshake from one host to one destination with one
// fingerprint, judged by the configured classification.
//
// Fields:
//   - Addresses: distinct destination addresses behind the target.
//   - Class: what the target is by the rules; ShownClass is what it is shown as.
//   - Live: seen live but not yet in a processed run.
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
	Live       bool        `json:"live"`
}

// ShownClass is the class an edge is shown under: new edges first, whatever
// they would otherwise be.
func (edge Edge) ShownClass() string {
	if edge.New {
		return ClassNew
	}

	return edge.Class
}

// Target is how the destination reads: its name if we know it, else the
// server name the client asked for, else the address.
func (edge Edge) Target() string {
	switch {
	case edge.ToName != edge.To:
		return edge.ToName
	case edge.SNI != "":
		return edge.SNI
	default:
		return edge.To
	}
}

// JA4a is the readable part of the fingerprint.
func (edge Edge) JA4a() string { return strings.SplitN(edge.JA4, "_", 2)[0] }

// CallKey is what a host calls: the target with the fingerprint.
func (edge Edge) CallKey() string { return edge.Target() + "\x00" + edge.JA4 }

// AddressCallKey is a call keyed by the caller's address.
func (edge Edge) AddressCallKey() string { return edge.From + "\x00" + edge.CallKey() }

// HostCallKey is a call keyed by the server and the caller's name.
func (edge Edge) HostCallKey() string {
	return edge.Server + "\x00" + edge.FromName + "\x00" + edge.CallKey()
}

// LinkKey is the caller's name with the target, whatever fingerprint.
func (edge Edge) LinkKey() string { return edge.FromName + "\x00" + edge.Target() }

// HandshakeKey names the stored handshakes of an edge: server, caller address,
// destination address and fingerprint.
func (edge Edge) HandshakeKey() string {
	return edge.Server + "|" + edge.From + "|" + edge.To + "|" + edge.JA4
}
