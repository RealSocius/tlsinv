package kit

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/sh"
)

// Service is, until the resolver exists, one JA4 fingerprint seen from a host.
type Service struct {
	JA4        string      `json:"ja4"`
	Handshakes int         `json:"handshakes"`
	First      time.Time   `json:"first"`
	Last       time.Time   `json:"last"`
	Labels     []string    `json:"labels"`
	TalksTo    []string    `json:"talks_to"`
	Client     Fingerprint `json:"client"`
}

type Host struct {
	IP       string    `json:"ip"`
	Name     string    `json:"name"`
	Services []Service `json:"services"`
}

type Handshake struct {
	Time   time.Time `json:"time"`
	Run    string    `json:"run"`
	Dst    string    `json:"dst"`
	Port   int       `json:"port"`
	SNI    string    `json:"sni"`
	JA4S   string    `json:"ja4s"`
	TLS    string    `json:"tls"`
	Label  string    `json:"label"`
	Cipher string    `json:"cipher"`
}

// Inventory lists every host the server's runs have seen, with the services
// each one ran, newest activity first.
func Inventory(s *Server) ([]Host, error) {
	from, err := handshakeSource(s)
	if err != nil || from == "" {
		return nil, err
	}
	var rows []struct {
		IP         string   `json:"ip"`
		JA4        string   `json:"ja4"`
		Handshakes int      `json:"handshakes"`
		First      string   `json:"first"`
		Last       string   `json:"last"`
		Labels     []string `json:"labels"`
		TalksTo    []string `json:"talks_to"`
	}
	err = query(s.Runs, `SELECT ip, ja4, count(*) AS handshakes,
			strftime(min(t), '%Y-%m-%dT%H:%M:%SZ') AS first, strftime(max(t), '%Y-%m-%dT%H:%M:%SZ') AS last,
			list(DISTINCT label) FILTER (WHERE label IS NOT NULL) AS labels,
			list(sni ORDER BY n DESC)[1:3] AS talks_to
		FROM (SELECT *, count(*) OVER (PARTITION BY ip, ja4, sni) AS n FROM (`+from+`))
		WHERE ja4 IS NOT NULL GROUP BY ip, ja4`, &rows)
	if err != nil {
		return nil, err
	}
	known, err := machineNames(s)
	if err != nil {
		return nil, err
	}
	hosts := map[string]*Host{}
	for _, r := range rows {
		h, ok := hosts[r.IP]
		if !ok {
			h = &Host{IP: r.IP, Name: s.HostName(r.IP)}
			if h.Name == r.IP && known[r.IP] != "" {
				h.Name = known[r.IP]
			}
			hosts[r.IP] = h
		}
		first, err := time.Parse(time.RFC3339, r.First)
		if err != nil {
			return nil, err
		}
		last, err := time.Parse(time.RFC3339, r.Last)
		if err != nil {
			return nil, err
		}
		h.Services = append(h.Services, Service{JA4: r.JA4, Handshakes: r.Handshakes, First: first, Last: last,
			Labels: r.Labels, TalksTo: distinct(r.TalksTo), Client: ParseJA4(r.JA4)})
	}
	list := make([]Host, 0, len(hosts))
	for _, h := range hosts {
		sort.Slice(h.Services, func(i, j int) bool { return h.Services[i].Handshakes > h.Services[j].Handshakes })
		list = append(list, *h)
	}
	sort.Slice(list, func(i, j int) bool { return hostLess(list[i], list[j]) })
	return list, nil
}

// Handshakes lists the handshakes behind one host, or behind one service of
// it when ja4 is given, newest first.
func Handshakes(s *Server, ip, ja4 string) ([]Handshake, error) {
	from, err := handshakeSource(s)
	if err != nil || from == "" {
		return nil, err
	}
	where := "ip = " + literal(ip)
	if ja4 != "" {
		where += " AND ja4 = " + literal(ja4)
	}
	var rows []struct {
		Time   string `json:"time"`
		Run    string `json:"run"`
		Dst    string `json:"dst"`
		Port   int    `json:"port"`
		SNI    string `json:"sni"`
		JA4S   string `json:"ja4s"`
		TLS    string `json:"tls"`
		Label  string `json:"label"`
		Cipher string `json:"cipher"`
	}
	err = query(s.Runs, `SELECT strftime(t, '%Y-%m-%dT%H:%M:%SZ') AS time, run, dst, port,
			coalesce(sni, '') AS sni, coalesce(ja4s, '') AS ja4s, coalesce(tls, '') AS tls,
			coalesce(label, '') AS label, coalesce(cipher, '') AS cipher
		FROM (`+from+`) WHERE `+where+` ORDER BY t DESC LIMIT 500`, &rows)
	if err != nil {
		return nil, err
	}
	out := make([]Handshake, 0, len(rows))
	for _, r := range rows {
		t, err := time.Parse(time.RFC3339, r.Time)
		if err != nil {
			return nil, err
		}
		out = append(out, Handshake{Time: t, Run: r.Run, Dst: r.Dst, Port: r.Port, SNI: r.SNI, JA4S: r.JA4S, TLS: r.TLS, Label: r.Label, Cipher: r.Cipher})
	}
	return out, nil
}

// handshakeSource is the SQL for one row per handshake across all processed
// runs of the server, with the oracle's label where a lab run has one. Empty
// when nothing is processed yet.
func handshakeSource(s *Server) (string, error) {
	if s.Connection.Type != "local" {
		return "", fmt.Errorf("%s: inventory over %s connections is not built yet; only local servers for now", s.Name, s.Connection.Type)
	}
	ssl, err := filepath.Glob(filepath.Join(s.Runs, "*", "derived", "ssl.parquet"))
	if err != nil || len(ssl) == 0 {
		return "", err
	}
	// One connection seen at two capture points of the same run, such as
	// inside a host and on its bridge, is still one handshake.
	src := `SELECT regexp_extract(run_path, '([^/]+)/derived/ssl.parquet$', 1) AS run, uid,
			to_timestamp(ts) AS t, "id.orig_h" AS ip, "id.resp_h" AS dst, "id.resp_p" AS port,
			server_name AS sni, ja4, ja4s, version AS tls, cipher
		FROM read_parquet('*/derived/ssl.parquet', filename = 'run_path', union_by_name = true)
		QUALIFY row_number() OVER (PARTITION BY run_path, "id.orig_h", "id.orig_p", "id.resp_h", "id.resp_p" ORDER BY ts) = 1`
	labelled, err := filepath.Glob(filepath.Join(s.Runs, "*", "derived", "labelled.parquet"))
	if err != nil {
		return "", err
	}
	if len(labelled) == 0 {
		return `SELECT *, NULL::VARCHAR AS label FROM (` + src + `)`, nil
	}
	return `SELECT h.*, l.comm AS label FROM (` + src + `) h
		LEFT JOIN (SELECT DISTINCT uid, comm FROM read_parquet('*/derived/labelled.parquet')) l USING (uid)`, nil
}

func query(dir, sql string, into any) error {
	out, err := sh.Out(dir, nil, "duckdb", "-json", "-c", sql)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == "" {
		return nil
	}
	return json.Unmarshal([]byte(out), into)
}

func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// hostLess puts named hosts first, alphabetically, then unnamed ones by
// address, so 10.0.0.9 comes before 10.0.0.10.
func hostLess(a, b Host) bool {
	aNamed, bNamed := a.Name != a.IP, b.Name != b.IP
	if aNamed != bNamed {
		return aNamed
	}
	if aNamed {
		return a.Name < b.Name
	}
	aIP, errA := netip.ParseAddr(a.IP)
	bIP, errB := netip.ParseAddr(b.IP)
	if errA != nil || errB != nil {
		return a.IP < b.IP
	}
	return aIP.Less(bIP)
}

// machineNames maps addresses to the machine names lab runs record in
// meta.json. A name given in the config still wins.
func machineNames(s *Server) (map[string]string, error) {
	metas, err := filepath.Glob(filepath.Join(s.Runs, "*", "meta.json"))
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, path := range metas {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var meta struct {
			Machines []struct {
				Name string `json:"name"`
				IP   string `json:"ip"`
			} `json:"machines"`
		}
		if err := json.Unmarshal(data, &meta); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, m := range meta.Machines {
			names[m.IP] = m.Name
		}
	}
	return names, nil
}

func distinct(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range items {
		if item != "" && !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}
