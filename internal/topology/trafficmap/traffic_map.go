// Package trafficmap folds edges into the traffic map and the host list, and
// draws the map as Mermaid or Graphviz DOT.
package trafficmap

import (
	"slices"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

func NewMap(edges []model.Edge) model.TrafficMap {
	trafficMap := model.TrafficMap{Links: links(edges)}
	trafficMap.Nodes = nodes(trafficMap.Links)
	trafficMap.InternalFanIns = internalFanIns(trafficMap.Links)
	trafficMap.ExternalDestinations = externalDestinations(trafficMap.Links)

	return trafficMap
}

// links folds edges into one link per host and target, in the edges' order.
func links(edges []model.Edge) []model.Link {
	byKey := map[string]*model.Link{}
	var order []string
	for _, edge := range edges {
		key := edge.LinkKey()
		link, ok := byKey[key]
		if !ok {
			link = &model.Link{From: edge.FromName, To: edge.Target(), Class: edge.Class, Internal: edge.Internal}
			byKey[key] = link
			order = append(order, key)
		}
		link.Handshakes += edge.Handshakes
		link.New = link.New || edge.New
		link.Labels = addLabels(link.Labels, edge.Processes)
	}

	folded := make([]model.Link, 0, len(order))
	for _, key := range order {
		slices.Sort(byKey[key].Labels)
		folded = append(folded, *byKey[key])
	}

	return folded
}

// addLabels appends the processes not yet among the labels.
func addLabels(labels, processes []string) []string {
	for _, process := range processes {
		if !slices.Contains(labels, process) {
			labels = append(labels, process)
		}
	}

	return labels
}

// nodes names every caller and target once, in the order the links first
// name them.
func nodes(foldedLinks []model.Link) []model.Node {
	seen := map[string]bool{}
	var named []model.Node
	for _, node := range endpoints(foldedLinks) {
		if !seen[node.Name] {
			seen[node.Name] = true
			named = append(named, node)
		}
	}

	return named
}

// endpoints lists each link's caller and target, link after link.
func endpoints(foldedLinks []model.Link) []model.Node {
	nodes := make([]model.Node, 0, 2*len(foldedLinks))
	for _, link := range foldedLinks {
		nodes = append(nodes, model.Node{Name: link.From, Internal: true}, model.Node{Name: link.To, Internal: link.Internal, Class: link.Class})
	}

	return nodes
}

// internalFanIns groups the links into internal targets, ordered by target
// and caller.
func internalFanIns(foldedLinks []model.Link) []model.FanIn {
	byTarget := map[string][]model.Link{}
	for _, link := range foldedLinks {
		if link.Internal {
			byTarget[link.To] = append(byTarget[link.To], link)
		}
	}

	fanIns := make([]model.FanIn, 0, len(byTarget))
	for target, targetLinks := range byTarget {
		slices.SortFunc(targetLinks, func(left, right model.Link) int { return strings.Compare(left.From, right.From) })
		fanIns = append(fanIns, model.FanIn{Target: target, Links: targetLinks})
	}
	slices.SortFunc(fanIns, func(left, right model.FanIn) int { return strings.Compare(left.Target, right.Target) })

	return fanIns
}

// externalDestinations groups the external targets by class, each with its
// sorted callers, ordered by name.
func externalDestinations(foldedLinks []model.Link) map[string][]model.Destination {
	byClass := map[string]map[string]*model.Destination{}
	for _, link := range foldedLinks {
		if link.Internal {
			continue
		}

		if byClass[link.Class] == nil {
			byClass[link.Class] = map[string]*model.Destination{}
		}
		destination, ok := byClass[link.Class][link.To]
		if !ok {
			destination = &model.Destination{Name: link.To}
			byClass[link.Class][link.To] = destination
		}
		destination.From = append(destination.From, link.From)
		destination.Handshakes += link.Handshakes
	}

	destinations := make(map[string][]model.Destination, len(byClass))
	for class, byName := range byClass {
		destinations[class] = sortedDestinations(byName)
	}

	return destinations
}

// sortedDestinations lists the destinations of one class by name, each with
// its callers sorted.
func sortedDestinations(byName map[string]*model.Destination) []model.Destination {
	destinations := make([]model.Destination, 0, len(byName))
	for _, destination := range byName {
		slices.Sort(destination.From)
		destinations = append(destinations, *destination)
	}
	slices.SortFunc(destinations, func(left, right model.Destination) int { return strings.Compare(left.Name, right.Name) })

	return destinations
}
