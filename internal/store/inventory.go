// Package store reads the processed runs of a server from DuckDB.
package store

import (
	"cmp"
	_ "embed"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/topology"
)

//go:embed inventory.sql
var inventoryQuery string

// Service is one JA4 fingerprint seen from a host.
type Service struct {
	JA4        string               `json:"ja4"`
	Handshakes int                  `json:"handshakes"`
	First      time.Time            `json:"first"`
	Last       time.Time            `json:"last"`
	Labels     []string             `json:"labels"`
	TalksTo    []string             `json:"talks_to"`
	Client     topology.Fingerprint `json:"client"`
}

// Host is an address with the services seen from it.
type Host struct {
	IP       string    `json:"ip"`
	Name     string    `json:"name"`
	Services []Service `json:"services"`
}

// serviceRow is one row of inventory.sql.
type serviceRow struct {
	IP         string   `json:"ip"`
	JA4        string   `json:"ja4"`
	Handshakes int      `json:"handshakes"`
	First      string   `json:"first"`
	Last       string   `json:"last"`
	Labels     []string `json:"labels"`
	TalksTo    []string `json:"talks_to"`
}

// Inventory lists every host the server's runs have seen, with the services
// each one ran, newest activity first.
func Inventory(dataServer *server.Server) ([]Host, error) {
	var serviceRows []serviceRow
	found, err := readHandshakes(dataServer, inventoryQuery, &serviceRows)
	if err != nil || !found {
		return nil, err
	}

	machines, err := machineNames(dataServer)
	if err != nil {
		return nil, err
	}

	hosts := map[string]*Host{}
	for _, row := range serviceRows {
		host, ok := hosts[row.IP]
		if !ok {
			host = &Host{IP: row.IP, Name: inventoryName(dataServer, machines, row.IP)}
			hosts[row.IP] = host
		}

		service, err := row.service()
		if err != nil {
			return nil, err
		}

		host.Services = append(host.Services, service)
	}

	sortedHosts := make([]Host, 0, len(hosts))
	for _, host := range hosts {
		slices.SortFunc(host.Services, compareServices)
		sortedHosts = append(sortedHosts, *host)
	}

	slices.SortFunc(sortedHosts, compareHosts)

	return sortedHosts, nil
}

// inventoryName is the config name of ip, else its machine name, else ip; unlike
// DisplayName, an empty machine name falls back to ip.
func inventoryName(dataServer *server.Server, machines map[string]string, ip string) string {
	if name := dataServer.HostName(ip); name != ip || machines[ip] == "" {
		return name
	}

	return machines[ip]
}

func (row serviceRow) service() (Service, error) {
	first, err := time.Parse(time.RFC3339, row.First)
	if err != nil {
		return Service{}, err
	}

	last, err := time.Parse(time.RFC3339, row.Last)
	if err != nil {
		return Service{}, err
	}

	return Service{
		JA4:        row.JA4,
		Handshakes: row.Handshakes,
		First:      first,
		Last:       last,
		Labels:     row.Labels,
		TalksTo:    distinct(row.TalksTo),
		Client:     topology.ParseJA4(row.JA4),
	}, nil
}

// distinct drops empty and repeated server names, keeping the first of each.
func distinct(serverNames []string) []string {
	seen := map[string]bool{}
	var distinctNames []string
	for _, serverName := range serverNames {
		if serverName != "" && !seen[serverName] {
			seen[serverName] = true
			distinctNames = append(distinctNames, serverName)
		}
	}

	return distinctNames
}

// compareServices puts the busiest service first, ties by JA4.
func compareServices(left, right Service) int {
	if left.Handshakes != right.Handshakes {
		return cmp.Compare(right.Handshakes, left.Handshakes)
	}

	return strings.Compare(left.JA4, right.JA4)
}

// compareHosts puts named hosts first, alphabetically, then unnamed ones by
// address, so 10.0.0.9 comes before 10.0.0.10.
func compareHosts(left, right Host) int {
	leftNamed, rightNamed := left.Name != left.IP, right.Name != right.IP
	if leftNamed && !rightNamed {
		return -1
	}

	if rightNamed && !leftNamed {
		return 1
	}

	if leftNamed && left.Name != right.Name {
		return strings.Compare(left.Name, right.Name)
	}

	leftIP, leftErr := netip.ParseAddr(left.IP)
	rightIP, rightErr := netip.ParseAddr(right.IP)
	if leftErr != nil || rightErr != nil {
		return strings.Compare(left.IP, right.IP)
	}

	return leftIP.Compare(rightIP)
}
