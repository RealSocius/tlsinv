// Package capture runs the passive sensor: a container that records pcaps,
// the evidence, and alongside them runs Zeek live on the same interface for a
// view that lags seconds rather than a rotation interval. Only the pcaps are
// sealed; the live log is for display.
package capture

import (
	"fmt"
	"os"
	"strconv"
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

type Options struct {
	// Into records into an open run (see run.Open) instead of starting a new
	// site run, as As: several sensors can then share one run.
	Into string
	As   string
	// Rotate is how often a pcap is closed and can be processed.
	Rotate time.Duration
}

// DefaultRotate matches the 5-minute delay decided for the field.
const DefaultRotate = 5 * time.Minute

// The container keeps its run in a label, so stop can end a run it opened.
const (
	labelRun  = "tlsinv.run"
	labelOwns = "tlsinv.owns-run"
)

func Start(iface string, opts Options) (run.Run, error) {
	if docker.Exists(docker.Sensor) {
		return run.Run{}, fmt.Errorf("%s exists already; run 'tlsinv capture stop' first", docker.Sensor)
	}
	if opts.Rotate < time.Second {
		return run.Run{}, fmt.Errorf("rotation %s is too short", opts.Rotate)
	}
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return run.Run{}, fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}

	var r run.Run
	pcapDir, liveDir, owns := []string{"raw", "pcap"}, []string{"live"}, opts.Into == ""
	if owns {
		if r, err = newSiteRun(iface, image); err != nil {
			return r, err
		}
	} else {
		if opts.As == "" {
			return run.Run{}, fmt.Errorf("recording into a run needs --as <sensor name>")
		}
		if r, err = run.Resolve(opts.Into); err != nil {
			return r, err
		}
		if !r.Recording() {
			return r, fmt.Errorf("%s is not open for recording", r.Dir)
		}
		pcapDir, liveDir = append(pcapDir, opts.As), append(liveDir, opts.As)
	}
	for _, dir := range [][]string{pcapDir, liveDir} {
		if err := os.MkdirAll(r.Path(dir...), 0o755); err != nil {
			return r, err
		}
	}

	// tcpdump: -s 0 full frames, a short snaplen would truncate the
	// ClientHello; -G with a timestamped name opens a new file every interval
	// and after every restart, so nothing is ever overwritten; -Z root, or it
	// drops to a user that cannot write the mount.
	// zeek: -C because virtual NICs offload checksums and Zeek would drop every
	// packet.
	// --restart: a crash costs the gap until Docker restarts it; the gap stays
	// visible in the file names.
	script := `cd /live && zeek -C -i ` + iface + ` local LogAscii::use_json=T >/dev/null 2>&1 &
exec tcpdump -i ` + iface + ` -s 0 -Z root -G ` + strconv.Itoa(int(opts.Rotate.Seconds())) + ` -w '/pcap/%Y%m%dT%H%M%SZ.pcap' 'tcp port 443'`
	_, err = sh.Out("", nil, "docker", "run", "-d", "--name", docker.Sensor, "--restart", "unless-stopped",
		"--label", labelRun+"="+r.Dir, "--label", labelOwns+"="+strconv.FormatBool(owns),
		"--network", "host", "--cap-add", "NET_RAW", "--cap-add", "NET_ADMIN", "-e", "TZ=UTC",
		"-v", r.Path(pcapDir...)+":/pcap", "-v", r.Path(liveDir...)+":/live",
		docker.SensorImage, "sh", "-c", script)
	return r, err
}

func newSiteRun(iface, image string) (run.Run, error) {
	code, err := run.CurrentCode()
	if err != nil {
		return run.Run{}, err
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
	return r, r.MarkRecording()
}

// Stop sends SIGTERM so tcpdump flushes; SIGKILL would leave a partial last
// packet behind. A site run the sensor opened itself stops recording with it;
// a shared run ends with 'tlsinv run seal'.
func Stop() error {
	dir, err := sh.Line("", "docker", "container", "inspect", "-f", `{{index .Config.Labels "`+labelRun+`"}}`, docker.Sensor)
	if err != nil {
		return err
	}
	owns, err := sh.Line("", "docker", "container", "inspect", "-f", `{{index .Config.Labels "`+labelOwns+`"}}`, docker.Sensor)
	if err != nil {
		return err
	}
	if _, err := sh.Out("", nil, "docker", "stop", "-t", "30", docker.Sensor); err != nil {
		return err
	}
	if _, err := sh.Out("", nil, "docker", "rm", docker.Sensor); err != nil {
		return err
	}
	if owns == "true" {
		return run.Run{Dir: dir}.EndRecording()
	}
	return nil
}

func Status() (string, error) {
	if !docker.Exists(docker.Sensor) {
		return "not running", nil
	}
	return sh.Line("", "docker", "container", "inspect", "-f",
		"running={{.State.Running}} restarts={{.RestartCount}} since={{.State.StartedAt}} run={{index .Config.Labels \""+labelRun+"\"}}", docker.Sensor)
}
