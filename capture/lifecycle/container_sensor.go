package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/RealSocius/tlsinv/capture/container"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/capture/systemd"
	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/run"
)

// containerSensor records with Zeek and tcpdump in the sensor container.
type containerSensor struct{}

// ownedSensor is a running sensor whose run ends when it stops.
type ownedSensor struct {
	name   string
	labels container.Labels
}

func (containerSensor) describe(metadata *model.RunMetadata) error {
	sensorImage, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}

	metadata.SensorImage = sensorImage

	return nil
}

func (containerSensor) start(setup sensorSetup) error {
	rotate := setup.options.Rotate
	policy, err := container.WritePolicy(setup.recording, setup.directories.Records, rotate)
	if err != nil {
		return err
	}

	labels := container.Labels{Run: setup.recording.Directory, OwnsRun: setup.ownsRun, Network: setup.network}
	environment := container.Environment(setup.device, setup.directories, policy, rotate, setup.options.Sample)

	return container.Run(setup.name, labels, environment)
}

func (containerSensor) stop(progress io.Writer) error {
	sensorNames, err := container.List()
	if err != nil {
		return err
	}

	if len(sensorNames) == 0 {
		return errors.New("no sensor is running")
	}

	// The refresh starts sensors, so it stops before they do.
	if err := stopRefresh(); err != nil {
		return err
	}

	// Read the labels while the containers still exist.
	networksByRun, err := ownedRuns(sensorNames)
	if err != nil {
		return err
	}

	for _, name := range sensorNames {
		if err := container.Remove(name); err != nil {
			return err
		}
	}

	if err := systemd.Stop(oracleUnit); err != nil {
		return err
	}

	for directory, networks := range networksByRun {
		recording := run.Run{Directory: directory}
		if err := mapContainers(recording, networks, progress); err != nil {
			return err
		}

		if err := recording.SealAll(); err != nil {
			return err
		}
	}

	return nil
}

func (containerSensor) status() (string, error) {
	sensorNames, err := container.List()
	if err != nil {
		return "", err
	}

	if len(sensorNames) == 0 {
		return model.NotRunning, nil
	}

	var statusLines []string
	for _, name := range sensorNames {
		sensorStatus, err := container.Status(name)
		if err != nil {
			return "", err
		}

		statusLines = append(statusLines, sensorStatus)
	}

	if systemd.Active(oracleUnit) {
		statusLines = append(statusLines, "oracle running")
	}

	if systemd.Active(refreshTimer) {
		statusLines = append(statusLines, "refresh every rotation")
	}

	return strings.Join(statusLines, "\n"), nil
}

// ownedRuns maps each run a sensor opened to its recorded networks.
func ownedRuns(sensorNames []string) (map[string][]string, error) {
	sensors, err := ownedSensors(sensorNames)
	if err != nil {
		return nil, err
	}

	networksByRun := map[string][]string{}
	for _, sensor := range sensors {
		networks := networksByRun[sensor.labels.Run]
		if sensor.labels.Network != "" {
			networks = append(networks, sensor.labels.Network)
		}

		networksByRun[sensor.labels.Run] = networks
	}

	return networksByRun, nil
}

// ownedSensors are the sensors that own their run, in the order given.
func ownedSensors(sensorNames []string) ([]ownedSensor, error) {
	var sensors []ownedSensor
	for _, name := range sensorNames {
		labels, err := container.LabelsOf(name)
		if err != nil {
			return nil, err
		}

		if labels.OwnsRun {
			sensors = append(sensors, ownedSensor{name: name, labels: labels})
		}
	}

	return sensors, nil
}
