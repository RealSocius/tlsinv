package topology

import "sort"

// Host is one host of one server, with what it calls and what calls it.
type Host struct {
	Server, IP, Name string
	Out, In          []Edge
}

// Hosts groups a server's edges by host: every caller and every internal
// target, sorted by name.
func Hosts(server string, edges []Edge) []Host {
	byIP := map[string]*Host{}
	get := func(ip, name string) *Host {
		if h, ok := byIP[ip]; ok {
			return h
		}
		byIP[ip] = &Host{Server: server, IP: ip, Name: name}
		return byIP[ip]
	}
	for _, e := range edges {
		get(e.From, e.FromName).Out = append(get(e.From, e.FromName).Out, e)
		if e.Internal {
			get(e.To, e.ToName).In = append(get(e.To, e.ToName).In, e)
		}
	}
	hosts := make([]Host, 0, len(byIP))
	for _, h := range byIP {
		hosts = append(hosts, *h)
	}
	sort.Slice(hosts, func(i, j int) bool { return hosts[i].Name < hosts[j].Name })
	return hosts
}
