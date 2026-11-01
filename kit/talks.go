package kit

import "fmt"

// Peer is the other end of a host's connections, aggregated.
type Peer struct {
	IP         string `json:"ip"`
	Name       string `json:"name"`
	Internal   bool   `json:"internal"`
	SNI        string `json:"sni"`
	Process    string `json:"process"`
	Server     string `json:"server_fingerprint"`
	Handshakes int    `json:"handshakes"`
}

// Talks is who a host connects to, and who connects to it. A destination
// counts as internal when the server has seen it as a source too, or knows
// its name.
type Talks struct {
	Calls    []Peer `json:"calls"`
	CalledBy []Peer `json:"called_by"`
}

func HostTalks(s *Server, ip string) (Talks, error) {
	from, err := handshakeSource(s)
	if err != nil || from == "" {
		return Talks{}, err
	}
	known, err := machineNames(s)
	if err != nil {
		return Talks{}, err
	}
	var sources []struct {
		IP string `json:"ip"`
	}
	if err := query(s.Runs, `SELECT DISTINCT ip FROM (`+from+`)`, &sources); err != nil {
		return Talks{}, err
	}
	internal := map[string]bool{}
	for _, src := range sources {
		internal[src.IP] = true
	}
	for addr := range known {
		internal[addr] = true
	}
	for addr := range s.Hosts {
		internal[addr] = true
	}
	name := func(addr string) string {
		if n := s.HostName(addr); n != addr {
			return n
		}
		if n, ok := known[addr]; ok {
			return n
		}
		return addr
	}

	var t Talks
	for _, side := range []struct {
		into  *[]Peer
		where string
		peer  string
	}{
		{&t.Calls, "ip = " + literal(ip), "dst"},
		{&t.CalledBy, "dst = " + literal(ip), "ip"},
	} {
		var rows []struct {
			Peer    string `json:"peer"`
			SNI     string `json:"sni"`
			Process string `json:"process"`
			Server  string `json:"server"`
			N       int    `json:"n"`
		}
		err := query(s.Runs, fmt.Sprintf(`SELECT %s AS peer, coalesce(sni, '') AS sni, coalesce(label, '') AS process,
				coalesce(ja4s, '') AS server, count(*) AS n
			FROM (%s) WHERE %s GROUP BY ALL ORDER BY n DESC`, side.peer, from, side.where), &rows)
		if err != nil {
			return Talks{}, err
		}
		for _, r := range rows {
			*side.into = append(*side.into, Peer{IP: r.Peer, Name: name(r.Peer), Internal: internal[r.Peer],
				SNI: r.SNI, Process: r.Process, Server: r.Server, Handshakes: r.N})
		}
	}
	return t, nil
}
