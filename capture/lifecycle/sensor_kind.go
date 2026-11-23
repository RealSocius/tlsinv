// Package lifecycle starts, refreshes and stops the sensors of a host.
package lifecycle

import (
	"io"

	"github.com/RealSocius/tlsinv/capture/container"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/run"
)

// sensorKind is one way of recording a host's pcaps.
//
// Methods:
//   - describe: add what identifies the recorder to the run's metadata.
//   - start: start one sensor.
//   - stop: stop every sensor of this kind and seal the runs they opened.
//   - status: one line per running sensor.
type sensorKind interface {
	describe(metadata *model.RunMetadata) error
	start(setup sensorSetup) error
	stop(progress io.Writer) error
	status() (string, error)
}

// sensorSetup is one sensor to start.
//
// Fields:
//   - network: the Docker network the sensor records, if any.
//   - ownsRun: stopping the sensor ends the run.
type sensorSetup struct {
	name        string
	device      string
	recording   run.Run
	directories container.Directories
	options     model.SensorOptions
	network     string
	ownsRun     bool
}

func kindFor(options model.SensorOptions) sensorKind {
	if options.Native {
		return nativeSensor{}
	}

	return containerSensor{}
}

// runningKind is the native sensor while its unit is active, otherwise the
// sensor containers.
func runningKind() sensorKind {
	if nativeRunning() {
		return nativeSensor{}
	}

	return containerSensor{}
}

func Stop(progress io.Writer) error { return runningKind().stop(progress) }

func Status() (string, error) { return runningKind().status() }
