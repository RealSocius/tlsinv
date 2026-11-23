package lifecycle

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/capture/container"
	"github.com/RealSocius/tlsinv/capture/dockernet"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/capture/systemd"
	"github.com/RealSocius/tlsinv/run"
)

func Refresh(options model.SensorOptions, progress io.Writer) error {
	sensorNames, err := container.List()
	if err != nil {
		return err
	}

	sensorsByRun, err := recordedNetworks(sensorNames)
	if err != nil {
		return err
	}

	liveNetworks, err := dockernet.Bridges()
	if err != nil {
		return err
	}

	for directory, sensorByNetwork := range sensorsByRun {
		if err := refreshRun(
			run.Run{Directory: directory},
			sensorByNetwork,
			liveNetworks,
			options,
			progress,
		); err != nil {
			return err
		}
	}

	return nil
}

// recordedNetworks maps each owned run to its networks and their sensors.
func recordedNetworks(sensorNames []string) (map[string]map[string]string, error) {
	sensors, err := ownedSensors(sensorNames)
	if err != nil {
		return nil, err
	}

	sensorsByRun := map[string]map[string]string{}
	for _, sensor := range sensors {
		if sensor.labels.Network == "" {
			continue
		}

		if sensorsByRun[sensor.labels.Run] == nil {
			sensorsByRun[sensor.labels.Run] = map[string]string{}
		}

		sensorsByRun[sensor.labels.Run][sensor.labels.Network] = sensor.name
	}

	return sensorsByRun, nil
}

func refreshRun(
	recording run.Run,
	sensorByNetwork map[string]string,
	liveNetworks []string,
	options model.SensorOptions,
	progress io.Writer,
) error {
	if err := stopGoneSensors(sensorByNetwork, liveNetworks, progress); err != nil {
		return err
	}

	if err := startNewSensors(recording, sensorByNetwork, liveNetworks, options, progress); err != nil {
		return err
	}

	return mapContainers(recording, slices.Sorted(maps.Keys(sensorByNetwork)), progress)
}

func stopGoneSensors(sensorByNetwork map[string]string, liveNetworks []string, progress io.Writer) error {
	for network, name := range sensorByNetwork {
		if slices.Contains(liveNetworks, network) {
			continue
		}

		fmt.Fprintf(progress, "network %s is gone, stopping %s\n", network, name)
		if err := container.Remove(name); err != nil {
			return err
		}

		delete(sensorByNetwork, network)
	}

	return nil
}

func startNewSensors(
	recording run.Run,
	sensorByNetwork map[string]string,
	liveNetworks []string,
	options model.SensorOptions,
	progress io.Writer,
) error {
	// The start patterns are kept in the run's meta.json; model.RunMetadata
	// cannot decode it, its Duration has no UnmarshalText.
	var metadata struct{ Interface string }
	if err := recording.ReadMeta(&metadata); err != nil {
		return err
	}

	for _, pattern := range networkPatterns(metadata.Interface) {
		if err := startMatchingSensors(
			recording,
			sensorByNetwork,
			liveNetworks,
			pattern,
			options,
			progress,
		); err != nil {
			return err
		}
	}

	return nil
}

// networkPatterns are the network patterns among a run's capture sources.
func networkPatterns(sources string) []string {
	var patterns []string
	for _, source := range strings.Fields(sources) {
		if pattern, ok := strings.CutPrefix(source, model.NetworkPrefix); ok {
			patterns = append(patterns, pattern)
		}
	}

	return patterns
}

// startMatchingSensors starts a sensor on every live network that matches
// pattern and has none yet.
func startMatchingSensors(
	recording run.Run,
	sensorByNetwork map[string]string,
	liveNetworks []string,
	pattern string,
	options model.SensorOptions,
	progress io.Writer,
) error {
	for _, network := range liveNetworks {
		if matched, _ := filepath.Match(pattern, network); !matched || sensorByNetwork[network] != "" {
			continue
		}

		if err := startNetworkSensor(recording, network, pattern, options, progress); err != nil {
			return err
		}

		sensorByNetwork[network] = container.Name(network)
	}

	return nil
}

func startNetworkSensor(recording run.Run, network, pattern string, options model.SensorOptions, progress io.Writer) error {
	bridge, err := dockernet.BridgeOf(network)
	if err != nil {
		return err
	}

	fmt.Fprintf(progress, "network %s matches %s, starting a sensor\n", network, pattern)
	options.Into, options.As = recording.Directory, network
	if _, err := startSensor(bridge, options, sensorRole{network: true, ownsRun: true}); err != nil {
		return fmt.Errorf("sensor %s: %w", network, err)
	}

	return nil
}

// startRefresh schedules 'tlsinv capture refresh' as a systemd timer.
func startRefresh(recording run.Run, options model.SensorOptions) error {
	tlsinvBinary, err := os.Executable()
	if err != nil {
		return err
	}

	every := options.Rotate.String()

	arguments := []string{
		"--unit=" + refreshUnit,
		"--description=tlsinv refresh " + recording.Directory,
		"--on-active=" + every,
		"--on-unit-active=" + every,
		tlsinvBinary, "capture", "refresh", "--rotate", every,
	}

	if sample := options.Sample; sample != nil {
		arguments = append(arguments,
			"--sample-every", time.Duration(sample.Every).String(),
			"--sample-for", time.Duration(sample.For).String(),
		)
	}

	return systemd.Run(arguments...)
}

// stopRefresh also stops a refresh in progress, so none starts a sensor into
// a run that is being stopped.
func stopRefresh() error {
	if !systemd.Active(refreshTimer) {
		return nil
	}

	if err := systemd.StopUnit(refreshTimer); err != nil {
		return err
	}

	return systemd.Stop(refreshService)
}
