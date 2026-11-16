// Package server is the configuration of the servers tlsinv captures on and
// everything done to them: deploy, capture control, sync.
package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/RealSocius/tlsinv/internal/topology"
)

// Connection types: local runs are a directory on this machine; for ssh,
// Target is a host from ~/.ssh/config, jump hosts included.
const (
	ConnectionLocal = "local"
	ConnectionSSH   = "ssh"
)

// Connection is how tlsinv reaches a server.
type Connection struct {
	Type   string `yaml:"type"`
	Target string `yaml:"target,omitempty"`
}

// Server is one configured server.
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

// PcapSample is a recording window: For out of every Every.
type PcapSample struct {
	Every string `yaml:"every"`
	For   string `yaml:"for"`
}

// Config is the tlsinv configuration file.
type Config struct {
	Servers []Server `yaml:"servers"`
	// Rules and Rank are the opinion: which connections belong to
	// which class, and which classes matter most. Empty means the defaults.
	Rules []topology.Rule `yaml:"classify,omitempty"`
	Rank  []string        `yaml:"priority,omitempty"`
	path  string
}

// ConfigPath is $XDG_CONFIG_HOME/tlsinv/config.yaml or its ~/.config default.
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

// LoadConfig reads the configuration; when none exists yet it returns an
// empty one, so a first start opens the server list instead of failing.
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

// Classes is the configured classification, the defaults where none is set.
func (c *Config) Classes() topology.Classes {
	classes := topology.Classes{Rules: c.Rules, Priority: c.Rank}
	if len(classes.Rules) == 0 {
		classes.Rules = topology.DefaultRules
	}
	if len(classes.Priority) == 0 {
		classes.Priority = topology.DefaultPriority
	}
	return classes
}

// Server returns the server called name.
func (c *Config) Server(name string) (*Server, error) {
	for i := range c.Servers {
		if c.Servers[i].Name == name {
			return &c.Servers[i], nil
		}
	}
	return nil, fmt.Errorf("no server %q in %s", name, c.path)
}

// AddServer validates s and appends it.
func (c *Config) AddServer(s Server) error {
	if s.Name == "" {
		return errors.New("a server needs a name")
	}
	if _, err := c.Server(s.Name); err == nil {
		return fmt.Errorf("server %q exists already", s.Name)
	}
	switch s.Connection.Type {
	case ConnectionLocal:
	case ConnectionSSH:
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

// NameHost names an address; an empty name removes it.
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

// DataDir is where the server's runs can be read on this machine: the runs
// themselves for a local server, a cache of their meta.json and derived/ for
// an ssh server. Raw data never leaves an ssh server.
func (s *Server) DataDir() string {
	if s.Connection.Type == ConnectionLocal {
		return s.Runs
	}
	return filepath.Join(cacheRoot(), s.Name)
}

func cacheRoot() string {
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, "tlsinv")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic("tlsinv: no home directory for the cache: " + err.Error())
	}
	return filepath.Join(home, ".cache", "tlsinv")
}

// processor is the server that processes s's pcaps: s itself, or the one it
// names under processing.
func (c *Config) processor(s *Server) (*Server, error) {
	if s.Processing == "" {
		return s, nil
	}
	p, err := c.Server(s.Processing)
	if err != nil {
		return nil, err
	}
	if err := p.requireSSH("processing"); err != nil {
		return nil, err
	}
	return p, nil
}
