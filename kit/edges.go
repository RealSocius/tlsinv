package kit

import (
	"sort"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/duck"
)

// Edge is every handshake from one host to one destination with one
// fingerprint, judged by the configured classification.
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
	// Live marks an edge seen live but not yet in a processed run.
	Live bool `json:"live"`
}

// Edges lists the server's connections from its processed runs, most
// important class first.
func Edges(cfg *Config, s *Server) ([]Edge, error) {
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
	// split one connection into many.
	err = duck.JSON(s.DataDir(), `SELECT ip, min(dst) AS dst, count(DISTINCT dst) AS addresses, coalesce(sni, '') AS sni, ja4, count(*) AS n,
			strftime(min(t), '%Y-%m-%dT%H:%M:%SZ') AS first, strftime(max(t), '%Y-%m-%dT%H:%M:%SZ') AS last,
			list(DISTINCT label) FILTER (WHERE label IS NOT NULL) AS processes,
			strftime(min(min(t)) OVER (), '%Y-%m-%dT%H:%M:%SZ') AS earliest
		FROM (`+from+`) WHERE ja4 IS NOT NULL
		GROUP BY ip, ja4, coalesce(sni, ''), CASE WHEN coalesce(sni, '') = '' THEN dst END`, &rows)
	if err != nil {
		return nil, err
	}
	known, err := knownHosts(s)
	if err != nil {
		return nil, err
	}
	edges := make([]Edge, 0, len(rows))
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
		e := Edge{Server: s.Name, From: r.IP, FromName: nameOf(s, known, r.IP), To: r.Dst, ToName: nameOf(s, known, r.Dst),
			SNI: r.SNI, Addresses: r.Addresses, JA4: r.JA4, Client: ParseJA4(r.JA4), Processes: r.Processes,
			Handshakes: r.N, First: first, Last: last, Internal: Internal(r.Dst, known)}
		e.Class = cfg.Classify(e.Internal, e.SNI)
		e.New = time.Since(first) < NewWindow && first.Sub(earliest) > NewWindow
		edges = append(edges, e)
	}
	SortEdges(cfg, edges)
	return edges, nil
}

// ClassOf is the class an edge is shown under: new edges first, whatever
// they would otherwise be.
func (e Edge) ClassOf() string {
	if e.New {
		return ClassNew
	}
	return e.Class
}

// SortEdges orders by class priority, then by name, so the order is the same
// on every refresh.
func SortEdges(cfg *Config, edges []Edge) {
	sort.SliceStable(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		if ra, rb := cfg.RankOf(a.ClassOf()), cfg.RankOf(b.ClassOf()); ra != rb {
			return ra < rb
		}
		if a.FromName != b.FromName {
			return a.FromName < b.FromName
		}
		if a.Target() != b.Target() {
			return a.Target() < b.Target()
		}
		if a.JA4 != b.JA4 {
			return a.JA4 < b.JA4
		}
		return a.To < b.To
	})
}

// Target is how the destination reads: its name if we know it, else the
// server name the client asked for, else the address.
func (e Edge) Target() string {
	switch {
	case e.ToName != e.To:
		return e.ToName
	case e.SNI != "":
		return e.SNI
	default:
		return e.To
	}
}

// JA4a is the readable part of the fingerprint.
func (e Edge) JA4a() string { return strings.SplitN(e.JA4, "_", 2)[0] }

// callKey is what a host calls: the target with the fingerprint.
func (e Edge) callKey() string { return e.Target() + "\x00" + e.JA4 }

// knownHosts maps the addresses the server can name: machines from lab runs
// and hosts named in the config.
func knownHosts(s *Server) (map[string]string, error) {
	known, err := machineNames(s)
	if err != nil {
		return nil, err
	}
	for ip, name := range s.Hosts {
		known[ip] = name
	}
	return known, nil
}

func nameOf(s *Server, known map[string]string, addr string) string {
	if n := s.HostName(addr); n != addr {
		return n
	}
	if n, ok := known[addr]; ok {
		return n
	}
	return addr
}
