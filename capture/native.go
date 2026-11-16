package capture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// The native sensor is tcpdump as a transient systemd unit: systemd restarts
// it after a crash, and stopping the unit leaves nothing installed. Where its
// run is kept between start and stop is a file next to the unit's state.
const (
	nativeUnit  = "tlsinv-capture"
	nativeState = "/run/tlsinv/capture"
)

func startNative(r run.Run, pcapDir, iface string, rotate time.Duration, owns bool) error {
	tcpdump, err := exec.LookPath("tcpdump")
	if err != nil {
		return err
	}
	// Same flags as the container: full frames, a new timestamped file every
	// interval and after every restart. -Z root keeps write access to the run.
	_, err = sh.Out("", nil, "systemd-run", "--unit="+nativeUnit, "--description=tlsinv capture "+r.Dir,
		"--property=Restart=always", "--property=RestartSec=2", "--setenv=TZ=UTC",
		tcpdump, "-i", iface, "-s", "0", "-Z", "root", "-G", strconv.Itoa(int(rotate.Seconds())),
		"-w", filepath.Join(pcapDir, "%Y%m%dT%H%M%SZ.pcap"), "tcp port 443")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(nativeState), 0o755); err != nil {
		return err
	}
	return os.WriteFile(nativeState, []byte(r.Dir+"\n"+strconv.FormatBool(owns)+"\n"), 0o644)
}

// stopNative sends SIGTERM through systemd, so tcpdump flushes its last pcap.
func stopNative() error {
	data, err := os.ReadFile(nativeState)
	if err != nil {
		return fmt.Errorf("native sensor running but its state is missing: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || lines[0] == "" {
		return fmt.Errorf("%s: want the run directory and whether the sensor owns it on two lines, got %q", nativeState, data)
	}
	owns, err := strconv.ParseBool(lines[1])
	if err != nil {
		return fmt.Errorf("%s: second line: %w", nativeState, err)
	}
	if err := stopUnit(nativeUnit); err != nil {
		return err
	}
	if err := os.Remove(nativeState); err != nil {
		return err
	}
	if owns {
		return run.Run{Dir: lines[0]}.SealAll()
	}
	return nil
}

func statusNative() (string, error) {
	out, err := sh.Line("", "systemctl", "show", nativeUnit, "--property=ActiveState,NRestarts,ExecMainStartTimestamp")
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(nativeState)
	if err != nil {
		return "", err
	}
	return "native " + strings.Join(strings.Fields(out), " ") + " run=" + strings.SplitN(string(data), "\n", 2)[0], nil
}
