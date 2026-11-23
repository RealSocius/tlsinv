// Package model holds the entities of the topology: edges, classes, traffic
// maps, fingerprints and live edges.
package model

import (
	"path"
	"slices"
	"time"
)

const (
	// ClassNew is not a rule: an edge is new when it first appeared within
	// NewWindow and the server has older data, so a first run is not all new.
	ClassNew          = "new"
	NewWindow         = 24 * time.Hour
	ClassUnclassified = "unclassified"
	ScopeInternal     = "internal"
	ScopeExternal     = "external"
)

// Rule assigns a class to a connection. The first matching rule wins.
//
// Fields:
//   - Scope: internal or external; empty matches both.
//   - SNI: glob over the server name the client asked for; empty matches all.
type Rule struct {
	Scope string `yaml:"scope,omitempty"`
	SNI   string `yaml:"sni,omitempty"`
	Class string `yaml:"class"`
}

// Classes is the configured classification.
//
// Fields:
//   - Rules: tried in order, the first match wins.
//   - Priority: classes most important first.
type Classes struct {
	Rules    []Rule
	Priority []string
}

// Classify returns the class of the first rule matching a connection.
func (classes Classes) Classify(internal bool, sni string) string {
	scope := Scope(internal)
	for _, rule := range classes.Rules {
		if rule.Scope != "" && rule.Scope != scope {
			continue
		}
		if rule.SNI != "" {
			if ok, err := path.Match(rule.SNI, sni); err != nil || !ok {
				continue
			}
		}

		return rule.Class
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

// RankOf orders a class by priority; unknown classes come last.
func (classes Classes) RankOf(class string) int {
	if rank := slices.Index(classes.Priority, class); rank >= 0 {
		return rank
	}

	return len(classes.Priority)
}
