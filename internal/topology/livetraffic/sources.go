package livetraffic

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

func Sources(edges []model.LiveEdge) []model.Source {
	byHost := map[string][]model.LiveEdge{}
	for _, edge := range edges {
		byHost[edge.FromName] = append(byHost[edge.FromName], edge)
	}

	bySignature := map[string][]string{}
	for host, hostEdges := range byHost {
		signature := callSignature(hostEdges)
		bySignature[signature] = append(bySignature[signature], host)
	}

	sources := make([]model.Source, 0, len(bySignature))
	for _, members := range bySignature {
		slices.Sort(members)
		sources = append(sources, fleetOf(members, byHost))
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Name < sources[j].Name })

	return sources
}

// callSignature is every call of a host, sorted, so hosts making the same
// calls share it.
func callSignature(hostEdges []model.LiveEdge) string {
	calls := make([]string, 0, len(hostEdges))
	for _, edge := range hostEdges {
		calls = append(calls, edge.CallKey())
	}
	slices.Sort(calls)

	return strings.Join(calls, "\x01")
}

// fleetOf sums the members' edges per call, in the members' order, keeping
// the newest events of each.
func fleetOf(members []string, byHost map[string][]model.LiveEdge) model.Source {
	source := model.Source{Name: fleetName(members), Members: members}
	indexByCall := map[string]int{}
	for _, edge := range memberEdges(members, byHost) {
		source.InWindow += edge.InWindow
		call := edge.CallKey()
		edgeIndex, ok := indexByCall[call]
		if !ok {
			indexByCall[call] = len(source.Edges)
			source.Edges = append(source.Edges, edge)
			continue
		}

		source.Edges[edgeIndex].Absorb(edge)
	}

	for edgeIndex := range source.Edges {
		source.Edges[edgeIndex].KeepNewestRecent()
	}

	return source
}

// memberEdges lists the members' edges, host after host.
func memberEdges(members []string, byHost map[string][]model.LiveEdge) []model.LiveEdge {
	var edges []model.LiveEdge
	for _, host := range members {
		edges = append(edges, byHost[host]...)
	}

	return edges
}

// fleetName is the members' common prefix with a star, such as
// "web-* (22)", or the first member and how many more.
func fleetName(members []string) string {
	if len(members) == 1 {
		return members[0]
	}

	prefix := members[0]
	for _, member := range members[1:] {
		prefix = sharedPrefix(prefix, member)
	}
	if len(prefix) < 3 {
		return fmt.Sprintf("%s +%d", members[0], len(members)-1)
	}

	return fmt.Sprintf("%s* (%d)", prefix, len(members))
}

// sharedPrefix shortens prefix until member starts with it.
func sharedPrefix(prefix, member string) string {
	for !strings.HasPrefix(member, prefix) {
		prefix = prefix[:len(prefix)-1]
	}

	return prefix
}
