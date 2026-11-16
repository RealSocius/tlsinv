package store

import (
	"time"

	"github.com/RealSocius/tlsinv/internal/duck"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
)

// Edges lists the server's connections from its processed runs, most
// important class first.
func Edges(classes topology.Classes, s *server.Server) ([]topology.Edge, error) {
	from, err := handshakeSource(s)
	if err != nil || from == "" {
		return nil, err
	}
	var rows []struct {
		IP        string   `json:"ip"`
		Dst       string   `json:"dst"`
		Addresses int      `json:"addresses"`
		SNI       string   `json:"sni"`
		JA4       string   `json:"ja4"`
		N         int      `json:"n"`
		First     string   `json:"first"`
		Last      string   `json:"last"`
		Processes []string `json:"processes"`
		Earliest  string   `json:"earliest"`
	}
	// A destination is its server name where the client sent one: services
	// behind a CDN answer from many changing addresses, and grouping by address
	// would split one connection into many.
	err = duck.JSON(s.DataDir(), `SELECT ip, min(dst) AS dst, count(DISTINCT dst) AS addresses, coalesce(sni, '') AS sni, ja4, count(*) AS n,
			strftime(min(t), '%Y-%m-%dT%H:%M:%SZ') AS first, strftime(max(t), '%Y-%m-%dT%H:%M:%SZ') AS last,
			list(DISTINCT label) FILTER (WHERE label IS NOT NULL) AS processes,
			strftime(min(min(t)) OVER (), '%Y-%m-%dT%H:%M:%SZ') AS earliest
		FROM (`+from+`) WHERE ja4 IS NOT NULL
		GROUP BY ip, ja4, coalesce(sni, ''), CASE WHEN coalesce(sni, '') = '' THEN dst END`, &rows)
	if err != nil {
		return nil, err
	}
	known, err := KnownHosts(s)
	if err != nil {
		return nil, err
	}
	edges := make([]topology.Edge, 0, len(rows))
	for _, r := range rows {
		first, err := time.Parse(time.RFC3339, r.First)
		if err != nil {
			return nil, err
		}
		last, err := time.Parse(time.RFC3339, r.Last)
		if err != nil {
			return nil, err
		}
		earliest, err := time.Parse(time.RFC3339, r.Earliest)
		if err != nil {
			return nil, err
		}
		e := topology.Edge{Server: s.Name, From: r.IP, FromName: NameOf(s, known, r.IP), To: r.Dst, ToName: NameOf(s, known, r.Dst),
			SNI: r.SNI, Addresses: r.Addresses, JA4: r.JA4, Client: topology.ParseJA4(r.JA4), Processes: r.Processes,
			Handshakes: r.N, First: first, Last: last, Internal: topology.Internal(r.Dst, known)}
		e.Class = classes.Classify(e.Internal, e.SNI)
		e.New = time.Since(first) < topology.NewWindow && first.Sub(earliest) > topology.NewWindow
		edges = append(edges, e)
	}
	topology.SortEdges(classes, edges)
	return edges, nil
}

// KnownHosts maps the addresses the server can name: machines from lab runs
// and hosts named in the config.
func KnownHosts(s *server.Server) (map[string]string, error) {
	known, err := machineNames(s)
	if err != nil {
		return nil, err
	}
	for ip, name := range s.Hosts {
		known[ip] = name
	}
	return known, nil
}

// NameOf is the config name of addr, else its machine name, else addr.
func NameOf(s *server.Server, known map[string]string, addr string) string {
	if n := s.HostName(addr); n != addr {
		return n
	}
	if n, ok := known[addr]; ok {
		return n
	}
	return addr
}
