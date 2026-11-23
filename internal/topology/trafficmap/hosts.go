package trafficmap

import (
	"sort"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

func Hosts(server string, edges []model.Edge) []model.Host {
	byIP := map[string]*model.Host{}
	for _, edge := range edges {
		caller := hostOf(byIP, server, edge.From, edge.FromName)
		caller.Out = append(caller.Out, edge)
		if edge.Internal {
			target := hostOf(byIP, server, edge.To, edge.ToName)
			target.In = append(target.In, edge)
		}
	}

	hosts := make([]model.Host, 0, len(byIP))
	for _, host := range byIP {
		hosts = append(hosts, *host)
	}
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })

	return hosts
}

// hostOf returns the host of an address, adding it under the first name
// seen for it.
func hostOf(byIP map[string]*model.Host, server, ip, name string) *model.Host {
	if host, ok := byIP[ip]; ok {
		return host
	}
	byIP[ip] = &model.Host{Server: server, IP: ip, Name: name}

	return byIP[ip]
}
