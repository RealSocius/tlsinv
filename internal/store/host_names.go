package store

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// KnownHosts maps the addresses the server can name: machines from lab runs
// and hosts named in the config.
func KnownHosts(dataServer *server.Server) (map[string]string, error) {
	known, err := machineNames(dataServer)
	if err != nil {
		return nil, err
	}

	maps.Copy(known, dataServer.Hosts)

	return known, nil
}

// DisplayName is the config name of address, else its machine name, else
// address.
func DisplayName(dataServer *server.Server, known map[string]string, address string) string {
	if configName := dataServer.HostName(address); configName != address {
		return configName
	}

	if machineName, ok := known[address]; ok {
		return machineName
	}

	return address
}

// machineNames maps addresses to the machine names lab runs record in
// meta.json.
func machineNames(dataServer *server.Server) (map[string]string, error) {
	metaFiles, err := filepath.Glob(filepath.Join(pipeline.LocationOf(dataServer).DataDirectory(), "*", run.MetaFile))
	if err != nil {
		return nil, err
	}

	names := map[string]string{}
	for _, path := range metaFiles {
		if err := addMachineNames(names, path); err != nil {
			return nil, err
		}
	}

	return names, nil
}

// addMachineNames adds the machines one meta.json records.
func addMachineNames(names map[string]string, path string) error {
	metaJSON, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var meta struct {
		Machines []struct {
			Name string `json:"name"`
			IP   string `json:"ip"`
		} `json:"machines"`
	}
	if err := json.Unmarshal(metaJSON, &meta); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	for _, machine := range meta.Machines {
		names[machine.IP] = machine.Name
	}

	return nil
}
