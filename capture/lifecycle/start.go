package lifecycle

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/RealSocius/tlsinv/capture/container"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

// sensorRole is set by StartAll and Refresh.
//
// Fields:
//   - network: the sensor records a Docker network.
//   - ownsRun: stopping the sensor ends the run.
type sensorRole struct{ network, ownsRun bool }

func Start(device string, options model.SensorOptions) (run.Run, error) {
	return startSensor(device, options, sensorRole{})
}

func startSensor(device string, options model.SensorOptions, role sensorRole) (run.Run, error) {
	name := container.Name(options.As)
	if err := checkStart(name, options); err != nil {
		return run.Run{}, err
	}

	kind := kindFor(options)
	metadata := model.RunMetadata{Interface: device, PcapSample: options.Sample}
	if err := kind.describe(&metadata); err != nil {
		return run.Run{}, err
	}

	recording, sensor, err := openSensorRun(metadata, options)
	if err != nil {
		return recording, err
	}

	directories := container.DirectoriesOf(sensor)
	if err := directories.Create(recording); err != nil {
		return recording, err
	}

	setup := sensorSetup{
		name:        name,
		device:      device,
		recording:   recording,
		directories: directories,
		options:     options,
		ownsRun:     options.Into == "" || role.ownsRun,
	}
	if role.network {
		setup.network = options.As
	}

	return recording, kind.start(setup)
}

func checkStart(name string, options model.SensorOptions) error {
	if docker.Exists(name) || nativeRunning() {
		return fmt.Errorf("sensor %s is running already; run 'tlsinv capture stop' first", name)
	}

	if options.Rotate < time.Second {
		return fmt.Errorf("rotation %s is too short", options.Rotate)
	}

	if sample := options.Sample; sample != nil && (sample.For < model.Duration(time.Second) || sample.For >= sample.Every) {
		return fmt.Errorf("sample window %s every %s: the window must be shorter than the interval",
			time.Duration(sample.For), time.Duration(sample.Every))
	}

	if options.Native && options.Sample != nil {
		return errors.New("the native sensor records pcaps only; sampling them would leave gaps without records")
	}

	return nil
}

// openSensorRun returns the run and the sensor's name in it, empty for a
// site run.
func openSensorRun(metadata model.RunMetadata, options model.SensorOptions) (run.Run, string, error) {
	if options.Into == "" {
		recording, err := newSiteRun(metadata)
		return recording, "", err
	}

	if options.As == "" {
		return run.Run{}, "", errors.New("recording into a run needs --as <sensor name>")
	}

	recording, err := run.Resolve(options.Into)
	if err != nil {
		return recording, "", err
	}

	if !recording.Recording() {
		return recording, "", fmt.Errorf("%s is not open for recording", recording.Directory)
	}

	return recording, options.As, nil
}

func newSiteRun(metadata model.RunMetadata) (run.Run, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return run.Run{}, err
	}

	kernel, err := shell.Line("", "uname", "-r")
	if err != nil {
		return run.Run{}, err
	}

	recording, header, err := run.Create(run.ProfileSite)
	if err != nil {
		return recording, err
	}

	metadata.Header, metadata.Host, metadata.Kernel = header, hostname, kernel
	if err := recording.WriteMeta(metadata); err != nil {
		return recording, err
	}

	// Seal meta.json before recording, so it cannot change unnoticed.
	if err := recording.Seal(run.MetaFile); err != nil {
		return recording, err
	}

	return recording, recording.MarkRecording()
}
