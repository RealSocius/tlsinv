package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
)

// printInventory prints the hosts of every configured server as indented
// JSON, keyed by server name.
func printInventory() error {
	config, err := server.LoadConfig()
	if err != nil {
		return err
	}

	hostsByServer := map[string][]store.Host{}
	for i := range config.Servers {
		hosts, err := store.Inventory(&config.Servers[i])
		if err != nil {
			return err
		}

		hostsByServer[config.Servers[i].Name] = hosts
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")

	return encoder.Encode(hostsByServer)
}

// graphCommand runs 'tlsinv graph [--format mermaid|dot]'.
func graphCommand(arguments []string) error {
	flags := flag.NewFlagSet("graph", flag.ContinueOnError)
	format := flags.String("format", topology.FormatMermaid, "mermaid or dot")
	if err := flags.Parse(arguments); err != nil {
		return err
	}

	return printGraph(*format)
}

// printGraph prints who calls whom across every configured server, in the
// given format.
func printGraph(format string) error {
	config, err := server.LoadConfig()
	if err != nil {
		return err
	}

	classes := config.Classes()
	var edges []topology.Edge
	for i := range config.Servers {
		serverEdges, err := store.Edges(classes, &config.Servers[i])
		if err != nil {
			return err
		}

		edges = append(edges, serverEdges...)
	}

	graph, err := topology.Graph(classes, topology.NewMap(edges), format)
	if err != nil {
		return err
	}

	fmt.Print(graph)

	return nil
}
