// Package kit is the backend behind every human front end of tlsinv: the
// servers you capture on, their runs, and the inventory built from them. It
// holds no UI types, so a terminal UI and a web UI can share it.
package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Connection struct {
	// local: runs are a directory on this machine. ssh: Target is a host from
	// ~/.ssh/config, jump hosts included.
	Type   string `yaml:"type"`
	Target string `yaml:"target,omitempty"`
}

type Server struct {
	Name       string     `yaml:"name"`
	Connection Connection `yaml:"connection"`
	// Runs is where the runs live on the server itself.
	Runs    string            `yaml:"runs"`
	Capture Capture           `yaml:"capture,omitempty"`
	Hosts   map[string]string `yaml:"hosts,omitempty"`
	// Processing names another server that processes this one's pcaps, for a
	// capture host that should run nothing but tcpdump.
	Processing string `yaml:"processing,omitempty"`
	// Workers caps how many pcaps the server processes at once; zero means
	// all its cores.
	Workers int `yaml:"workers,omitempty"`
}

// Capture is how 'tlsinv server start' runs the sensor on an ssh server.
type Capture struct {
	Interface string `yaml:"interface,omitempty"`
	// Rotate is how often a pcap is closed and can be processed; it bounds
	// how far processed data lags. The live view does not depend on it.
	Rotate string `yaml:"rotate,omitempty"`
	// Native records with the host's tcpdump instead of the sensor container.
	Native bool `yaml:"native,omitempty"`
	// Sample limits the pcaps to windows, such as 5m every 1h; empty records
	// them all the time. Zeek's records always cover everything.
	Sample *PcapSample `yaml:"sample,omitempty"`
	// Networks are Docker networks recorded on their bridges, one sensor
	// each, in addition to Interface; a pattern such as
	// app_default_* follows a blue/green slot.
	Networks []string `yaml:"networks,omitempty"`
	// Oracle records alongside which process opened each connection.
	Oracle bool `yaml:"oracle,omitempty"`
}

type PcapSample struct {
	Every string `yaml:"every"`
	For   string `yaml:"for"`
}

type Config struct {
	Servers []Server `yaml:"servers"`
	// Rules and Rank are the opinion: which connections belong to
	// which class, and which classes matter most. Empty means the defaults.
	Rules []Rule   `yaml:"classify,omitempty"`
	Rank  []string `yaml:"priority,omitempty"`
	path  string
}

func ConfigPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "tlsinv", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "tlsinv", "config.yaml"), nil
}

// LoadConfig returns an empty configuration when none exists yet, so a first
// start opens the server list instead of failing.
func LoadConfig() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	cfg := &Config{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func (c *Config) Save() error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

func (c *Config) Path() string { return c.path }

func (c *Config) Server(name string) (*Server, error) {
	for i := range c.Servers {
		if c.Servers[i].Name == name {
			return &c.Servers[i], nil
		}
	}
	return nil, fmt.Errorf("no server %q in %s", name, c.path)
}

func (c *Config) AddServer(s Server) error {
	if s.Name == "" {
		return errors.New("a server needs a name")
	}
	if _, err := c.Server(s.Name); err == nil {
		return fmt.Errorf("server %q exists already", s.Name)
	}
	switch s.Connection.Type {
	case "local":
	case "ssh":
		if s.Connection.Target == "" {
			return errors.New("an ssh server needs a target")
		}
	default:
		return fmt.Errorf("connection type %q: use local or ssh", s.Connection.Type)
	}
	if s.Runs == "" {
		return errors.New("a server needs a runs directory")
	}
	c.Servers = append(c.Servers, s)
	return nil
}

// HostName returns the name given to an address, or the address itself.
func (s *Server) HostName(ip string) string {
	if name, ok := s.Hosts[ip]; ok {
		return name
	}
	return ip
}

func (s *Server) NameHost(ip, name string) {
	if s.Hosts == nil {
		s.Hosts = map[string]string{}
	}
	if name == "" {
		delete(s.Hosts, ip)
		return
	}
	s.Hosts[ip] = name
}
