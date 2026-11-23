package lifecycle

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/capture/systemd"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

// nativeState holds the native sensor's run between start and stop.
const nativeState = "/run/tlsinv/capture"

// nativeSensor records with the host's tcpdump as a systemd unit, with
// sensor.sh's flags: no Docker, no Zeek, nothing installed.
type nativeSensor struct{}

func nativeRunning() bool { return systemd.Active(nativeUnit) }

func (nativeSensor) describe(metadata *model.RunMetadata) error {
	tcpdumpVersion, err := shell.Line("", "tcpdump", "--version")
	if err != nil {
		return fmt.Errorf("tcpdump: %w", err)
	}

	metadata.Tcpdump = strings.SplitN(tcpdumpVersion, "\n", 2)[0]
	return nil
}

func (nativeSensor) start(setup sensorSetup) error {
	tcpdump, err := exec.LookPath("tcpdump")
	if err != nil {
		return err
	}

	pcapDirectory := setup.recording.Path(setup.directories.Pcaps)
	err = systemd.Run(
		"--unit="+nativeUnit,
		"--description=tlsinv capture "+setup.recording.Directory,
		"--property=Restart=always",
		"--property=RestartSec=2",
		"--setenv=TZ=UTC",
		tcpdump, "-i", setup.device, "-s", "0", "-Z", "root", "-G", model.Seconds(setup.options.Rotate),
		"-w", filepath.Join(pcapDirectory, "%Y%m%dT%H%M%SZ.pcap"), "tcp port 443",
	)
	if err != nil {
		return err
	}

	// stop reads the run and whether the sensor owns it from here.
	if err := os.MkdirAll(filepath.Dir(nativeState), 0o755); err != nil {
		return err
	}

	savedState := setup.recording.Directory + "\n" + strconv.FormatBool(setup.ownsRun) + "\n"
	return os.WriteFile(nativeState, []byte(savedState), 0o644)
}

// stop sends SIGTERM through systemd, so tcpdump flushes its last pcap.
func (nativeSensor) stop(io.Writer) error {
	savedState, err := os.ReadFile(nativeState)
	if err != nil {
		return fmt.Errorf("native sensor running but its state is missing: %w", err)
	}

	stateLines := strings.Split(strings.TrimSpace(string(savedState)), "\n")
	if len(stateLines) != 2 || stateLines[0] == "" {
		return fmt.Errorf("%s: want the run directory and whether the sensor owns it on two lines, got %q", nativeState, savedState)
	}

	owns, err := strconv.ParseBool(stateLines[1])
	if err != nil {
		return fmt.Errorf("%s: second line: %w", nativeState, err)
	}

	if err := systemd.Stop(nativeUnit); err != nil {
		return err
	}

	if err := os.Remove(nativeState); err != nil {
		return err
	}

	if owns {
		return run.Run{Directory: stateLines[0]}.SealAll()
	}

	return nil
}

func (nativeSensor) status() (string, error) {
	unitState, err := systemd.Show(nativeUnit, "ActiveState,NRestarts,ExecMainStartTimestamp")
	if err != nil {
		return "", err
	}

	savedState, err := os.ReadFile(nativeState)
	if err != nil {
		return "", err
	}

	runDirectory := strings.SplitN(string(savedState), "\n", 2)[0]
	return "native " + strings.Join(strings.Fields(unitState), " ") + " run=" + runDirectory, nil
}
