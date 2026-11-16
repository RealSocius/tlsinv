package kit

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

// Classes in the order they matter, most important first. "new" is not a
// rule: an edge is new when it first appeared within NewWindow of now, and
// the server has data from before that, so a first run is not all new.
var defaultPriority = []string{ClassNew, "dependency", "unknown-external", "registry", "code-hosting", "os-updates"}

const (
	ClassNew  = "new"
	NewWindow = 24 * time.Hour
)

var defaultRules = []Rule{
	{Scope: "internal", Class: "dependency"},
	{SNI: "*.ubuntu.com", Class: "os-updates"},
	{SNI: "registry-1.docker.io", Class: "registry"},
	{SNI: "*.docker.io", Class: "registry"},
	{SNI: "*.docker.com", Class: "registry"},
	{SNI: "pypi.org", Class: "registry"},
	{SNI: "github.com", Class: "code-hosting"},
	{Scope: "external", Class: "unknown-external"},
}

func (c *Config) rules() []Rule {
	if len(c.Rules) > 0 {
		return c.Rules
	}
	return defaultRules
}

// Priority is the configured order of classes, or the default one.
func (c *Config) Priority() []string {
	if len(c.Rank) > 0 {
		return c.Rank
	}
	return defaultPriority
}

// Classify names the class of a connection to the destination dst with
// server name sni. internal says whether dst belongs to our own network.
func (c *Config) Classify(internal bool, sni string) string {
	scope := Scope(internal)
	for _, r := range c.rules() {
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
	return "unclassified"
}

func Scope(internal bool) string {
	if internal {
		return "internal"
	}
	return "external"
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

// Rank orders a class by priority; unknown classes come last.
func (c *Config) RankOf(class string) int {
	for i, p := range c.Priority() {
		if p == class {
			return i
		}
	}
	return len(c.Priority())
}
