package model

import (
	"errors"
	"fmt"

	"github.com/RealSocius/tlsinv/internal/topology"
)

// Config is the tlsinv configuration file; Rules and Rank classify and rank
// connections, empty means the defaults.
type Config struct {
	Servers []Server        `yaml:"servers"`
	Rules   []topology.Rule `yaml:"classify,omitempty"`
	Rank    []string        `yaml:"priority,omitempty"`
	path    string
}

// Classes is the configured classification, the defaults where none is set.
func (config *Config) Classes() topology.Classes {
	classes := topology.Classes{Rules: config.Rules, Priority: config.Rank}
	if len(classes.Rules) == 0 {
		classes.Rules = topology.DefaultRules
	}
	if len(classes.Priority) == 0 {
		classes.Priority = topology.DefaultPriority
	}

	return classes
}

func (config *Config) Server(name string) (*Server, error) {
	for i := range config.Servers {
		if config.Servers[i].Name == name {
			return &config.Servers[i], nil
		}
	}

	return nil, fmt.Errorf("no server %q in %s", name, config.path)
}

// AddServer validates server and appends it.
func (config *Config) AddServer(server Server) error {
	if server.Name == "" {
		return errors.New("a server needs a name")
	}

	if _, err := config.Server(server.Name); err == nil {
		return fmt.Errorf("server %q exists already", server.Name)
	}

	switch server.Connection.Type {
	case ConnectionLocal:
	case ConnectionSSH:
		if server.Connection.Target == "" {
			return errors.New("an ssh server needs a target")
		}
	default:
		return fmt.Errorf("connection type %q: use local or ssh", server.Connection.Type)
	}

	if server.Runs == "" {
		return errors.New("a server needs a runs directory")
	}

	config.Servers = append(config.Servers, server)

	return nil
}

// ProcessingServer is the server that processes server's pcaps: server
// itself, or the one it names under processing.
func ProcessingServer(config *Config, server *Server) (*Server, error) {
	if server.Processing == "" {
		return server, nil
	}

	processing, err := config.Server(server.Processing)
	if err != nil {
		return nil, err
	}

	if err := RequireSSH(processing, "processing"); err != nil {
		return nil, err
	}

	return processing, nil
}
