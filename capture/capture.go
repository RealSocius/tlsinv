// Package capture runs the passive sensor: a container that records hourly
// pcaps into a site run. The pcaps are the evidence; Zeek reads them later
// (package ingest), so every JA4 can be recomputed by another implementation.
package capture

import (
	"fmt"
	"os"
	"time"

	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

type Meta struct {
	ID          string   `json:"id"`
	Profile     string   `json:"profile"`
	Started     string   `json:"started"`
	Interface   string   `json:"interface"`
	Code        run.Code `json:"tlsinv"`
	SensorImage string   `json:"sensor_image"`
	Host        string   `json:"host"`
	Kernel      string   `json:"kernel"`
}

func Start(iface string) (run.Run, error) {
	if docker.Exists(docker.Sensor) {
		return run.Run{}, fmt.Errorf("%s exists already; run 'tlsinv capture stop' first", docker.Sensor)
	}
	code, err := run.CurrentCode()
	if err != nil {
		return run.Run{}, err
	}
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return run.Run{}, fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		return run.Run{}, err
	}
	kernel, err := sh.Line("", "uname", "-r")
	if err != nil {
		return run.Run{}, err
	}

	r, err := run.New("site")
	if err != nil {
		return run.Run{}, err
	}
	if err := os.MkdirAll(r.Path("raw", "pcap"), 0o755); err != nil {
		return r, err
	}
	meta := Meta{
		ID: r.ID(), Profile: "site", Started: time.Now().UTC().Format(time.RFC3339),
		Interface: iface, Code: code, SensorImage: image, Host: host, Kernel: kernel,
	}
	if err := r.WriteMeta(meta); err != nil {
		return r, err
	}
	if err := r.Seal(run.MetaFile); err != nil {
		return r, err
	}

	// -s 0: full frames, a short snaplen would truncate the ClientHello.
	// -G 3600 with a timestamped name: a new file every hour and after every
	// restart, so a restart can never overwrite what was recorded before it.
	// -Z root: tcpdump otherwise drops to its own user and cannot write the mount.
	// --restart: a crash costs the gap until Docker restarts it, not the rest of
	// the observation window; the gap stays visible in the file timestamps.
	_, err = sh.Out("", nil, "docker", "run", "-d", "--name", docker.Sensor, "--restart", "unless-stopped",
		"--network", "host", "--cap-add", "NET_RAW", "--cap-add", "NET_ADMIN", "-e", "TZ=UTC",
		"-v", r.Path("raw", "pcap")+":/pcap",
		docker.SensorImage,
		"tcpdump", "-i", iface, "-s", "0", "-Z", "root", "-G", "3600", "-w", "/pcap/%Y%m%dT%H%M%SZ.pcap", "tcp port 443")
	return r, err
}

// Stop sends SIGTERM so tcpdump flushes; SIGKILL would leave a partial last
// packet behind.
func Stop() error {
	if _, err := sh.Out("", nil, "docker", "stop", "-t", "30", docker.Sensor); err != nil {
		return err
	}
	_, err := sh.Out("", nil, "docker", "rm", docker.Sensor)
	return err
}

func Status() (string, error) {
	if !docker.Exists(docker.Sensor) {
		return "not running", nil
	}
	return sh.Line("", "docker", "container", "inspect", "-f",
		"running={{.State.Running}} restarts={{.RestartCount}} since={{.State.StartedAt}}", docker.Sensor)
}
