package dockernet

import (
	"slices"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// Snapshot is what Docker reports about the recorded networks at one moment.
//
// Fields:
//   - Containers: docker network inspect of the networks still present.
//   - Images: every container of the host with its image, as JSON lines.
//   - Missing: networks removed meanwhile, such as by a blue/green switch.
type Snapshot struct {
	Containers []byte
	Images     []byte
	Missing    []string
}

// Inspect returns no Containers when none of networks exists.
func Inspect(networks []string) (Snapshot, error) {
	var snapshot Snapshot
	if len(networks) == 0 {
		return snapshot, nil
	}

	networkNames, err := shell.Out("", nil, "docker", "network", "ls", "--format", "{{.Name}}")
	if err != nil {
		return snapshot, err
	}

	existingNames := strings.Fields(networkNames)
	var presentNetworks []string
	for _, network := range networks {
		if !slices.Contains(existingNames, network) {
			snapshot.Missing = append(snapshot.Missing, network)
			continue
		}

		presentNetworks = append(presentNetworks, network)
	}

	if len(presentNetworks) == 0 {
		return snapshot, nil
	}

	networkInspection, err := shell.Out("", nil, "docker", append([]string{"network", "inspect"}, presentNetworks...)...)
	if err != nil {
		return snapshot, err
	}

	containerImages, err := shell.Out("", nil, "docker", "ps", "--no-trunc", "--format",
		`{"name":{{json .Names}},"image":{{json .Image}},"id":{{json .ID}},"created":{{json .CreatedAt}}}`)
	if err != nil {
		return snapshot, err
	}

	snapshot.Containers, snapshot.Images = []byte(networkInspection), []byte(containerImages)
	return snapshot, nil
}
