// Package dockernet finds the Docker networks a sensor records and inspects
// their containers.
package dockernet

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// Resolve finds the one network matching pattern, e.g. app_default_*.
func Resolve(pattern string) (name, bridge string, err error) {
	networks, err := Bridges()
	if err != nil {
		return "", "", err
	}

	var matchingNetworks []string
	for _, network := range networks {
		if ok, _ := filepath.Match(pattern, network); ok {
			matchingNetworks = append(matchingNetworks, network)
		}
	}

	if len(matchingNetworks) != 1 {
		return "", "", fmt.Errorf("docker network %q matches %d networks: %v", pattern, len(matchingNetworks), matchingNetworks)
	}

	bridge, err = BridgeOf(matchingNetworks[0])
	return matchingNetworks[0], bridge, err
}

func Bridges() ([]string, error) {
	bridgeNames, err := shell.Out("", nil, "docker", "network", "ls", "--filter", "driver=bridge", "--format", "{{.Name}}")
	return strings.Fields(bridgeNames), err
}

// BridgeOf falls back to Docker's br-<id> for an unnamed bridge.
func BridgeOf(network string) (string, error) {
	bridge, err := shell.Line("", "docker", "network", "inspect", "-f", `{{index .Options "com.docker.network.bridge.name"}}`, network)
	if err != nil || bridge != "" {
		return bridge, err
	}

	networkID, err := shell.Line("", "docker", "network", "inspect", "-f", "{{.Id}}", network)
	if err != nil {
		return "", err
	}

	return "br-" + networkID[:12], nil
}
