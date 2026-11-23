package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/RealSocius/tlsinv/capture/dockernet"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/run"
)

type plannedSensor struct {
	name, device string
	network      bool
}

func StartAll(sources []string, options model.SensorOptions, oracle bool, progress io.Writer) (run.Run, error) {
	if options.Native || options.Into != "" {
		return run.Run{}, errors.New("several interfaces record with the sensor container into a run of their own")
	}

	plannedSensors, err := planSensors(sources)
	if err != nil {
		return run.Run{}, err
	}

	interfaceBySensor, networks := sensorInterfaces(plannedSensors)
	metadata := model.RunMetadata{
		Interface:  strings.Join(sources, " "),
		Sensors:    interfaceBySensor,
		Oracle:     oracle,
		PcapSample: options.Sample,
	}
	if err := (containerSensor{}).describe(&metadata); err != nil {
		return run.Run{}, err
	}

	recording, err := newSiteRun(metadata)
	if err != nil {
		return recording, err
	}

	// Map the containers before any handshake is recorded.
	if err := mapContainers(recording, networks, progress); err != nil {
		return recording, err
	}

	if err := startPlannedSensors(recording, plannedSensors, options); err != nil {
		return recording, err
	}

	if len(networks) > 0 {
		if err := startRefresh(recording, options); err != nil {
			return recording, err
		}
	}

	if oracle {
		return recording, startOracle(recording)
	}

	return recording, nil
}

func planSensors(sources []string) ([]plannedSensor, error) {
	var plannedSensors []plannedSensor
	seenNames := map[string]bool{}
	for _, source := range sources {
		sensor := plannedSensor{name: source, device: source}

		if pattern, ok := strings.CutPrefix(source, model.NetworkPrefix); ok {
			name, bridge, err := dockernet.Resolve(pattern)
			if err != nil {
				return nil, err
			}

			sensor = plannedSensor{name: name, device: bridge, network: true}
		}

		if seenNames[sensor.name] {
			return nil, fmt.Errorf("%s is given twice", sensor.name)
		}

		seenNames[sensor.name] = true
		plannedSensors = append(plannedSensors, sensor)
	}

	return plannedSensors, nil
}

// sensorInterfaces are the device of each planned sensor and the names of
// the sensors on Docker networks.
func sensorInterfaces(plannedSensors []plannedSensor) (map[string]string, []string) {
	interfaceBySensor := make(map[string]string, len(plannedSensors))
	var networks []string
	for _, sensor := range plannedSensors {
		interfaceBySensor[sensor.name] = sensor.device
		if sensor.network {
			networks = append(networks, sensor.name)
		}
	}

	return interfaceBySensor, networks
}

func startPlannedSensors(recording run.Run, plannedSensors []plannedSensor, options model.SensorOptions) error {
	for _, sensor := range plannedSensors {
		sensorOptions := options
		sensorOptions.Into, sensorOptions.As = recording.Directory, sensor.name
		if _, err := startSensor(sensor.device, sensorOptions, sensorRole{network: sensor.network, ownsRun: true}); err != nil {
			return fmt.Errorf("sensor %s: %w (tlsinv capture stop ends the rest)", sensor.name, err)
		}
	}

	return nil
}
