package inventory

import (
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
)

// visibleHosts are the hosts of every server from its processed runs and,
// with live on, the live edges not processed yet, narrowed by the filter.
func (tab Tab) visibleHosts(config *server.Config, liveEdges *topology.LiveEdges) []topology.Host {
	classes := config.Classes()
	currentLiveEdges := tab.currentLiveEdges(classes, liveEdges)

	var hosts []topology.Host
	for _, configured := range config.Servers {
		hosts = append(hosts, topology.Hosts(configured.Name, tab.serverEdges(configured.Name, classes, currentLiveEdges))...)
	}

	return matchingHosts(hosts, strings.ToLower(tab.filter))
}

// currentLiveEdges are the live edges counted up to now, or none with live off.
func (tab Tab) currentLiveEdges(classes topology.Classes, liveEdges *topology.LiveEdges) []topology.LiveEdge {
	if !tab.live {
		return nil
	}

	return liveEdges.Edges(classes, time.Now())
}

// serverEdges are a server's processed edges and, with live on, its live
// edges not processed yet.
func (tab Tab) serverEdges(serverName string, classes topology.Classes, liveEdges []topology.LiveEdge) []topology.Edge {
	edges := tab.edgesByServer[serverName]
	if !tab.live {
		return edges
	}

	return topology.MergeLive(classes, edges, serverLiveEdges(serverName, liveEdges))
}

// matchingHosts are the hosts whose name or address contains the lowercase
// needle; an empty needle matches every host.
func matchingHosts(hosts []topology.Host, needle string) []topology.Host {
	var matching []topology.Host
	for _, host := range hosts {
		if needle == "" || strings.Contains(strings.ToLower(host.Name+" "+host.IP), needle) {
			matching = append(matching, host)
		}
	}

	return matching
}

func serverLiveEdges(serverName string, liveEdges []topology.LiveEdge) []topology.LiveEdge {
	var edges []topology.LiveEdge
	for _, edge := range liveEdges {
		if edge.Server == serverName {
			edges = append(edges, edge)
		}
	}

	return edges
}

// hostItems is what the host does: who calls it first, then its own calls,
// grouped by class in priority order.
func hostItems(host topology.Host) []inventoryItem {
	items := callerItems(host.In)
	class := ""
	for _, edge := range host.Out {
		if edge.ShownClass() != class {
			class = edge.ShownClass()
			items = append(items, inventoryItem{kind: itemHeading, title: class})
		}
		items = append(items, inventoryItem{kind: itemOut, edge: edge})
	}

	return items
}

// callerItems are the incoming edges under a "called by" heading, or none.
func callerItems(incoming []topology.Edge) []inventoryItem {
	if len(incoming) == 0 {
		return nil
	}

	items := make([]inventoryItem, 0, len(incoming)+1)
	items = append(items, inventoryItem{kind: itemHeading, title: "called by"})
	for _, edge := range incoming {
		items = append(items, inventoryItem{kind: itemIn, edge: edge})
	}

	return items
}

// selection is the host and the connection under the cursor, if any.
func (tab Tab) selection(hosts []topology.Host) (topology.Host, *inventoryItem, bool) {
	if len(hosts) == 0 {
		return topology.Host{}, nil, false
	}

	host := hosts[min(tab.selectedHost, len(hosts)-1)]
	items := hostItems(host)
	if len(items) == 0 {
		return host, nil, true
	}

	item := items[min(tab.selectedItem, len(items)-1)]

	return host, &item, true
}
