// Package topology is who calls whom: edges, their classes and the models
// built from them. It does no I/O.
package topology

import (
	"net/netip"
	"path"
	"time"
)

// Rule assigns a class to a connection. The first matching rule wins. Scope
// is internal or external; SNI is a glob over the server name the client
// asked for.
type Rule struct {
	Scope string `yaml:"scope,omitempty"`
	SNI   string `yaml:"sni,omitempty"`
	Class string `yaml:"class"`
}

// DefaultPriority lists the classes most important first.
var DefaultPriority = []string{ClassNew, "dependency", "unknown-external", "registry", "code-hosting", "os-updates"}

const (
	// ClassNew is not a rule: an edge is new when it first appeared within
	// NewWindow and the server has older data, so a first run is not all new.
	ClassNew          = "new"
	NewWindow         = 24 * time.Hour
	ClassUnclassified = "unclassified"
	ScopeInternal     = "internal"
	ScopeExternal     = "external"
)

// DefaultRules apply when the config names no rules.
var DefaultRules = []Rule{
	{Scope: ScopeInternal, Class: "dependency"},
	{SNI: "*.ubuntu.com", Class: "os-updates"},
	{SNI: "registry-1.docker.io", Class: "registry"},
	{SNI: "*.docker.io", Class: "registry"},
	{SNI: "*.docker.com", Class: "registry"},
	{SNI: "pypi.org", Class: "registry"},
	{SNI: "github.com", Class: "code-hosting"},
	{Scope: ScopeExternal, Class: "unknown-external"},
}

// Classes is the configured classification.
type Classes struct {
	Rules    []Rule
	Priority []string
}

// Classify returns the class of the first rule matching a connection.
func (c Classes) Classify(internal bool, sni string) string {
	scope := Scope(internal)
	for _, r := range c.Rules {
		if r.Scope != "" && r.Scope != scope {
			continue
		}
		if r.SNI != "" {
			if ok, err := path.Match(r.SNI, sni); err != nil || !ok {
				continue
			}
		}
		return r.Class
	}
	return ClassUnclassified
}

// Scope is the rule scope of a destination.
func Scope(internal bool) string {
	if internal {
		return ScopeInternal
	}
	return ScopeExternal
}

// Internal decides whether an address is ours: a host the server knows by
// name, or a private address.
func Internal(addr string, known map[string]string) bool {
	if _, ok := known[addr]; ok {
		return true
	}
	ip, err := netip.ParseAddr(addr)
	return err == nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// RankOf orders a class by priority; unknown classes come last.
func (c Classes) RankOf(class string) int {
	for i, p := range c.Priority {
		if p == class {
			return i
		}
	}
	return len(c.Priority)
}
