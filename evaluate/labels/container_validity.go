package labels

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/evaluate/model"
	"github.com/RealSocius/tlsinv/run"
)

// dockerNetwork is one network of a container map, as docker network inspect prints it.
type dockerNetwork struct {
	Containers map[string]struct{ Name, IPv4Address string }
}

// addressOwners is which container owned which address in each container map of a run, oldest map first.
//
// Fields:
//   - mapTimes: each map's stamp in Unix seconds.
//   - owners: per map, the container name of each address.
//   - addresses: every address any map shows.
type addressOwners struct {
	mapTimes  []float64
	owners    []map[string]string
	addresses map[string]bool
}

// containerMachines takes the hosts of a run that recorded Docker networks from its container maps.
//
// Rules:
//   - Maps: raw/containers.<UTC>.json, taken at start, every rotation and stop.
//   - Each container is a host under its name.
//   - Between two maps an address belongs to the container either of them shows it with.
//   - Two maps that show it with different containers (a redeploy in between) leave that window unlabelled.
func containerMachines(recording run.Run, warnings io.Writer) ([]model.Machine, error) {
	mapFiles, err := filepath.Glob(recording.Path(run.ContainerMap("*")))
	if err != nil {
		return nil, err
	}
	if len(mapFiles) == 0 {
		return nil, errors.New(run.MetaFile + " lists no machines and the run has no container maps: there are no host addresses to label by")
	}

	slices.Sort(mapFiles)
	history, err := readContainerMaps(mapFiles)
	if err != nil {
		return nil, err
	}

	var machines []model.Machine
	for ip := range history.addresses {
		machines = append(machines, history.ownerWindows(ip, warnings)...)
	}

	sort.Slice(machines, func(i, j int) bool {
		if machines[i].IP != machines[j].IP {
			return machines[i].IP < machines[j].IP
		}
		return machines[j].From != nil && (machines[i].From == nil || *machines[i].From < *machines[j].From)
	})

	return machines, nil
}

// readContainerMaps reads the maps in the given order.
func readContainerMaps(mapFiles []string) (addressOwners, error) {
	history := addressOwners{
		mapTimes:  make([]float64, len(mapFiles)),
		owners:    make([]map[string]string, len(mapFiles)),
		addresses: map[string]bool{},
	}

	for i, path := range mapFiles {
		mapTime, owners, err := readContainerMap(path)
		if err != nil {
			return addressOwners{}, err
		}

		history.mapTimes[i] = mapTime
		history.owners[i] = owners
		markAddresses(history.addresses, owners)
	}

	return history, nil
}

// readContainerMap reads one map's stamp in Unix seconds and the container
// name of each address it shows.
func readContainerMap(path string) (float64, map[string]string, error) {
	mapTime, err := time.Parse(run.StampLayout, run.ContainerMapStamp(path))
	if err != nil {
		return 0, nil, fmt.Errorf("%s: %w", path, err)
	}

	mapContent, err := os.ReadFile(path)
	if err != nil {
		return 0, nil, err
	}

	var networks []dockerNetwork
	if err := json.Unmarshal(mapContent, &networks); err != nil {
		return 0, nil, fmt.Errorf("%s: %w", path, err)
	}

	owners := map[string]string{}
	for _, network := range networks {
		addNetworkOwners(owners, network)
	}

	return float64(mapTime.Unix()), owners, nil
}

// addNetworkOwners records the container name of each address on a network.
func addNetworkOwners(owners map[string]string, network dockerNetwork) {
	for _, container := range network.Containers {
		ip, _, _ := strings.Cut(container.IPv4Address, "/")
		owners[ip] = container.Name
	}
}

func markAddresses(addresses map[string]bool, owners map[string]string) {
	for ip := range owners {
		addresses[ip] = true
	}
}

// ownerWindows merges the consecutive map windows in which one container owns
// ip into one machine each.
func (history addressOwners) ownerWindows(ip string, warnings io.Writer) []model.Machine {
	var machines []model.Machine
	var open *model.Machine
	for i := range history.owners {
		name := history.windowOwner(ip, i, warnings)
		var from, until *float64
		if i > 0 {
			from = &history.mapTimes[i]
		}
		if i+1 < len(history.owners) {
			until = &history.mapTimes[i+1]
		}

		if open != nil && open.Name == name {
			open.To = until
			continue
		}

		if open != nil {
			machines = append(machines, *open)
			open = nil
		}
		if name != "" {
			open = &model.Machine{Name: name, IP: ip, From: from, To: until}
		}
	}

	if open != nil {
		machines = append(machines, *open)
	}

	return machines
}

// windowOwner is the container that owns ip from map i to the next, or ""
// when the two maps disagree.
func (history addressOwners) windowOwner(ip string, i int, warnings io.Writer) string {
	name := history.owners[i][ip]
	if i+1 >= len(history.owners) {
		return name
	}

	next := history.owners[i+1][ip]
	if name == "" {
		return next
	}

	if next != "" && next != name {
		fmt.Fprintf(warnings, "%s changes from %s to %s between two maps, left unlabelled there\n", ip, name, next)
		return ""
	}

	return name
}
