// Package model holds the configuration of the servers tlsinv captures on.
package model

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	ConnectionLocal = "local"
	ConnectionSSH   = "ssh"
)

// Connection is how tlsinv reaches a server.
type Connection struct {
	Type   string `yaml:"type"`
	Target string `yaml:"target,omitempty"`
}

// Server is one entry of the configuration.
//
// Fields:
//   - Runs: where the runs live on the server itself.
//   - Hosts: names given to addresses.
//   - Processing: another server that processes this one's pcaps, for a
//     capture host that should run nothing but tcpdump.
//   - Workers: how many pcaps the server processes at once; zero means all
//     its cores.
type Server struct {
	Name       string            `yaml:"name"`
	Connection Connection        `yaml:"connection"`
	Runs       string            `yaml:"runs"`
	Capture    Capture           `yaml:"capture,omitempty"`
	Hosts      map[string]string `yaml:"hosts,omitempty"`
	Processing string            `yaml:"processing,omitempty"`
	Workers    int               `yaml:"workers,omitempty"`
}

// Capture is how 'tlsinv server start' runs the sensor on an ssh server.
//
// Fields:
//   - Rotate: how often a pcap is closed and can be processed; it bounds how
//     far processed data lags. The live view does not depend on it.
//   - Native: record with the host's tcpdump instead of the sensor container.
//   - Sample: limits the pcaps to windows, such as 5m every 1h; empty records
//     them all the time. Zeek's records always cover everything.
//   - Networks: Docker networks recorded on their bridges, one sensor each,
//     in addition to Interface; a pattern such as app_default_* follows a
//     blue/green slot.
//   - Oracle: record alongside which process opened each connection.
type Capture struct {
	Interface string      `yaml:"interface,omitempty"`
	Rotate    string      `yaml:"rotate,omitempty"`
	Native    bool        `yaml:"native,omitempty"`
	Sample    *PcapSample `yaml:"sample,omitempty"`
	Networks  []string    `yaml:"networks,omitempty"`
	Oracle    bool        `yaml:"oracle,omitempty"`
}

// PcapSample is a recording window: For out of every Every.
type PcapSample struct {
	Every string `yaml:"every"`
	For   string `yaml:"for"`
}

// HostName returns the name given to an address, or the address itself.
func (server *Server) HostName(ip string) string {
	if name, ok := server.Hosts[ip]; ok {
		return name
	}

	return ip
}

// NameHost names an address; an empty name removes it.
func (server *Server) NameHost(ip, name string) {
	if server.Hosts == nil {
		server.Hosts = map[string]string{}
	}

	if name == "" {
		delete(server.Hosts, ip)
		return
	}

	server.Hosts[ip] = name
}

// CacheDirectory is where a sync puts an ssh server's meta.json and derived/;
// raw data never leaves an ssh server.
func (server *Server) CacheDirectory() string {
	return filepath.Join(CacheRoot(), server.Name)
}

// RequireSSH fails for a local server, which action does not apply to.
func RequireSSH(server *Server, action string) error {
	if server.Connection.Type != ConnectionSSH {
		return fmt.Errorf("%s is a local server; %s is for ssh servers (local runs are recorded with tlsinv capture or the lab)", server.Name, action)
	}

	return nil
}

func CacheRoot() string {
	if directory := os.Getenv("XDG_CACHE_HOME"); directory != "" {
		return filepath.Join(directory, "tlsinv")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		panic("tlsinv: no home directory for the cache: " + err.Error())
	}

	return filepath.Join(home, ".cache", "tlsinv")
}
