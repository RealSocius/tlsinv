// Package capture runs the passive sensor: a container in which Zeek reads
// the interface live, every port, and tcpdump records TCP/443 pcaps, all the
// time or in sample windows. Zeek's records, rotated with the pcaps, are the
// evidence of what was seen; the pcaps let a sample of them be recomputed by
// an independent implementation. See README.md.
package capture

import (
	_ "embed"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed Dockerfile
var Dockerfile []byte

// Meta is the meta.json of a run the sensor opened.
type Meta struct {
	ID          string   `json:"id"`
	Profile     string   `json:"profile"`
	Started     string   `json:"started"`
	Interface   string   `json:"interface"`
	Code        run.Code `json:"tlsinv"`
	SensorImage string   `json:"sensor_image,omitempty"`
	PcapSample  *Sample  `json:"pcap_sample,omitempty"`
	// Sensors maps each sensor of a run recording several interfaces to its
	// interface; Oracle says whether the host's oracle recorded alongside.
	Sensors map[string]string `json:"sensors,omitempty"`
	Oracle  bool              `json:"oracle,omitempty"`
	Tcpdump string            `json:"tcpdump,omitempty"`
	Host    string            `json:"host"`
	Kernel  string            `json:"kernel"`
}

// Options configure a sensor.
type Options struct {
	// Into records into an open run (see run.Open) instead of starting a new
	// site run, as As: several sensors can then share one run.
	Into string
	As   string
	// Rotate is how often a pcap is closed and can be processed.
	Rotate time.Duration
	// Native records with the host's tcpdump under systemd instead of the
	// sensor container: no Docker, no live Zeek, nothing installed.
	Native bool
	// Sample limits the pcaps to windows; nil records them all the time.
	Sample *Sample
}

// sensorSpec is set by StartAll and Refresh: the sensor records a Docker
// network, and stopping it ends the run StartAll opened.
type sensorSpec struct{ network, ownsRun bool }

// Sample records pcaps for For once in every Every, aligned to UTC, starting
// at an offset drawn anew for every interval: a fixed phase could coincide
// with jobs that run at the same minute every hour. The windows actually
// recorded are the pcaps' names.
type Sample struct {
	Every  Duration `json:"every"`
	For    Duration `json:"for"`
	Offset string   `json:"offset"`
}

// NewSample is the sample the flags ask for, nil when they ask for none.
func NewSample(every, window time.Duration) *Sample {
	if every == 0 && window == 0 {
		return nil
	}
	return &Sample{Every: Duration(every), For: Duration(window), Offset: "random per interval"}
}

// Duration marshals as text such as 5m0s.
type Duration time.Duration

func (d Duration) MarshalText() ([]byte, error) { return []byte(time.Duration(d).String()), nil }

// DefaultRotate bounds how far processed data lags behind the capture.
const DefaultRotate = 5 * time.Minute

// The container keeps its run in a label, so stop can end a run it opened,
// and its Docker network, so stop can map the network's containers again.
const (
	labelRun     = "tlsinv.run"
	labelOwns    = "tlsinv.owns-run"
	labelNetwork = "tlsinv.network"
)

// Start starts a sensor on iface.
func Start(iface string, opts Options) (run.Run, error) {
	return startSensor(iface, opts, sensorSpec{})
}

func startSensor(iface string, opts Options, spec sensorSpec) (run.Run, error) {
	name := sensorName(opts.As)
	if err := checkStart(name, opts); err != nil {
		return run.Run{}, err
	}
	meta, err := sensorMeta(iface, opts)
	if err != nil {
		return run.Run{}, err
	}
	r, sensor, err := openSensorRun(meta, opts)
	if err != nil {
		return r, err
	}
	pcapDir, liveDir, recordDir := run.PcapDir(sensor), run.LiveDir(sensor), run.RecordDir(sensor)
	for _, dir := range []string{pcapDir, liveDir, recordDir} {
		if err := os.MkdirAll(r.Path(dir), 0o755); err != nil {
			return r, err
		}
	}
	owns := opts.Into == "" || spec.ownsRun
	if opts.Native {
		return r, startNative(r, r.Path(pcapDir), iface, opts.Rotate, owns)
	}
	policy, err := sealPolicy(r, recordDir, opts.Rotate)
	if err != nil {
		return r, err
	}
	network := ""
	if spec.network {
		network = opts.As
	}
	_, err = sh.Out("", nil, "docker", "run", "-d", "--name", name, "--restart", "unless-stopped",
		"--label", labelRun+"="+r.Dir, "--label", labelOwns+"="+strconv.FormatBool(owns), "--label", labelNetwork+"="+network,
		"--network", "host", "--cap-add", "NET_RAW", "--cap-add", "NET_ADMIN", "-e", "TZ=UTC",
		"-v", r.Dir+":/run", docker.SensorImage, "bash", "-c",
		sensorScript(iface, "/run/"+liveDir, "/run/"+recordDir, "/run/"+pcapDir, "/run/"+policy, opts))
	return r, err
}

func checkStart(name string, opts Options) error {
	if docker.Exists(name) || unitActive(nativeUnit) {
		return fmt.Errorf("sensor %s is running already; run 'tlsinv capture stop' first", name)
	}
	if opts.Rotate < time.Second {
		return fmt.Errorf("rotation %s is too short", opts.Rotate)
	}
	if s := opts.Sample; s != nil && (s.For < Duration(time.Second) || s.For >= s.Every) {
		return fmt.Errorf("sample window %s every %s: the window must be shorter than the interval", time.Duration(s.For), time.Duration(s.Every))
	}
	if opts.Native && opts.Sample != nil {
		return fmt.Errorf("the native sensor records pcaps only; sampling them would leave gaps without records")
	}
	return nil
}

func sensorMeta(iface string, opts Options) (Meta, error) {
	meta := Meta{Interface: iface, PcapSample: opts.Sample}
	if opts.Native {
		version, err := sh.Line("", "tcpdump", "--version")
		if err != nil {
			return meta, fmt.Errorf("tcpdump: %w", err)
		}
		meta.Tcpdump = strings.SplitN(version, "\n", 2)[0]
		return meta, nil
	}
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return meta, fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}
	meta.SensorImage = image
	return meta, nil
}

func openSensorRun(meta Meta, opts Options) (r run.Run, sensor string, err error) {
	if opts.Into == "" {
		r, err = newSiteRun(meta)
		return r, "", err
	}
	if opts.As == "" {
		return run.Run{}, "", fmt.Errorf("recording into a run needs --as <sensor name>")
	}
	if r, err = run.Resolve(opts.Into); err != nil {
		return r, "", err
	}
	if !r.Recording() {
		return r, "", fmt.Errorf("%s is not open for recording", r.Dir)
	}
	return r, opts.As, nil
}

func sealPolicy(r run.Run, recordDir string, rotate time.Duration) (string, error) {
	policy := path.Join(recordDir, "sensor.zeek")
	if err := os.WriteFile(r.Path(policy), []byte(zeekPolicy("/run/"+recordDir, rotate)), 0o644); err != nil {
		return "", err
	}
	return policy, r.Seal(policy)
}

// recordStreams are the Zeek logs kept as evidence; every other log is
// rotated away and deleted, so the live directory stays bounded.
var recordStreams = []string{run.StreamSSL, run.StreamCaptureLoss, run.StreamHTTP}

// zeekPolicy rotates Zeek's logs with the pcaps into dir as
// <stream>.<UTC open time>.log. The rename is atomic, so every .log there is
// complete; sensorScript compresses it, the only writer of a .log.gz.
func zeekPolicy(dir string, rotate time.Duration) string {
	seconds := strconv.Itoa(int(rotate.Seconds()))
	return `redef Log::default_rotation_interval = ` + seconds + `sec;
redef Log::default_rotation_dir = "` + dir + `";
redef CaptureLoss::watch_interval = ` + seconds + `sec;

function tlsinv_name(ri: Log::RotationFmtInfo): Log::RotationPath
	{
	return Log::RotationPath($file_basename=fmt("%s.%s", ri$path, strftime("%Y%m%dT%H%M%SZ", ri$open)));
	}
redef Log::rotation_format_func = tlsinv_name;

const tlsinv_keep: set[string] = { "` + strings.Join(recordStreams, `", "`) + `" };

function tlsinv_postprocess(info: Log::RotationInfo): bool
	{
	if ( info$path !in tlsinv_keep )
		return unlink(info$fname);
	return T;
	}
redef Log::default_rotation_postprocessors += { [Log::WRITER_ASCII] = tlsinv_postprocess };
`
}

// sensorScript is the container's process 1. On SIGTERM it stops Zeek and
// tcpdump, so tcpdump flushes its last pcap. Zeek does not rotate when it
// stops, and after a crash it would truncate its open log on start, so the
// open log is moved into the records as <stream>.<last write>-unrotated.log,
// on stop and on start. Rotated logs are compressed every 10 seconds; a .log.gz
// is complete, since gzip writes a temporary name and renames it.
//
// tcpdump: -s 0 full frames, a short snaplen would truncate the ClientHello;
// -G with a timestamped name opens a new file every interval and after every
// restart, so nothing is ever overwritten; -Z root, or it drops to a user that
// cannot write the mount.
// zeek: -C because virtual NICs offload checksums and Zeek would drop every
// packet.
// --restart: a crash costs the gap until Docker restarts it; the gap stays
// visible in the file names.
func sensorScript(iface, liveDir, recordDir, pcapDir, policy string, opts Options) string {
	tcpdump := `tcpdump -i ` + iface + ` -s 0 -Z root -G ` + strconv.Itoa(int(opts.Rotate.Seconds())) + ` -w '` + pcapDir + `/%Y%m%dT%H%M%SZ.pcap' 'tcp port 443'`
	if s := opts.Sample; s != nil {
		every, window := strconv.Itoa(int(time.Duration(s.Every).Seconds())), strconv.Itoa(int(time.Duration(s.For).Seconds()))
		// -W ends tcpdump after the window's files, before it opens one more
		// at the window's end; timeout ends a window joined midway.
		files := strconv.Itoa(int((time.Duration(s.For) + opts.Rotate - 1) / opts.Rotate))
		tcpdump = `while :; do
	now=$(date +%s); period=$((now - now % ` + every + `))
	start=$((period + $(shuf -i 0-$((` + every + ` - ` + window + `)) -n 1))); end=$((start + ` + window + `))
	[ "$now" -lt "$start" ] && sleep "$((start - now))" && now=$(date +%s)
	[ "$now" -lt "$end" ] && timeout "$((end - now))" ` + strings.Replace(tcpdump, " -w ", " -W "+files+" -w ", 1) + `
	sleep "$((period + ` + every + ` - $(date +%s)))"
done`
	}
	return `set -u
compress() {
	for f in ` + recordDir + `/*.log; do
		[ -e "$f" ] && gzip -n -c "$f" > "$f.gz.tmp" && mv "$f.gz.tmp" "$f.gz" && rm "$f"
	done
}
collect() {
	for s in ` + strings.Join(recordStreams, " ") + `; do
		f=` + liveDir + `/$s.log
		[ -s "$f" ] && mv "$f" ` + recordDir + `/$s.$(date -u -r "$f" +%Y%m%dT%H%M%SZ)-unrotated.log
	done
	compress
}
collect
trap 'trap "" TERM; kill -TERM 0; wait; collect; exit 0' TERM
while :; do sleep 10; compress; done &
cd ` + liveDir + ` && zeek -C -i ` + iface + ` local ` + policy + ` LogAscii::use_json=T >/dev/null 2>&1 &
` + tcpdump + ` &
wait
`
}

func newSiteRun(meta Meta) (run.Run, error) {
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
	r, err := run.New(run.ProfileSite)
	if err != nil {
		return r, err
	}
	meta.ID, meta.Profile, meta.Started = r.ID(), run.ProfileSite, time.Now().UTC().Format(time.RFC3339)
	meta.Code, meta.Host, meta.Kernel = code, host, kernel
	if err := r.WriteMeta(meta); err != nil {
		return r, err
	}
	if err := r.Seal(run.MetaFile); err != nil {
		return r, err
	}
	return r, r.MarkRecording()
}

// Stop stops every sensor of this host with SIGTERM, so tcpdump flushes;
// SIGKILL would leave a partial last packet behind. A run a sensor opened
// itself stops recording with it, after its Docker networks are mapped again
// and its oracle is stopped; a shared run ends with 'tlsinv run seal'.
func Stop() error {
	if unitActive(nativeUnit) {
		return stopNative()
	}
	names, err := sensors()
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("no sensor is running")
	}
	if err := stopRefresh(); err != nil {
		return err
	}
	owned, err := ownedRuns(names)
	if err != nil {
		return err
	}
	if err := mapOwnedNetworks(owned); err != nil {
		return err
	}
	for _, name := range names {
		if err := removeSensor(name); err != nil {
			return err
		}
	}
	if unitActive(oracleUnit) {
		if err := stopUnit(oracleUnit); err != nil {
			return err
		}
	}
	for dir := range owned {
		if err := (run.Run{Dir: dir}).SealAll(); err != nil {
			return err
		}
	}
	return nil
}

func ownedRuns(names []string) (map[string][]string, error) {
	owned := map[string][]string{}
	for _, name := range names {
		dir, owns, network, err := sensorInfo(name)
		if err != nil {
			return nil, err
		}
		if owns {
			owned[dir] = append(owned[dir], network)
		}
	}
	return owned, nil
}

func mapOwnedNetworks(owned map[string][]string) error {
	for dir, networks := range owned {
		var mapped []string
		for _, n := range networks {
			if n != "" {
				mapped = append(mapped, n)
			}
		}
		if len(mapped) > 0 {
			if err := mapContainers(run.Run{Dir: dir}, mapped); err != nil {
				return err
			}
		}
	}
	return nil
}

// sensorInfo reads a sensor's labels: its run, whether it opened that run
// itself, and the Docker network it records, if any.
func sensorInfo(name string) (dir string, owns bool, network string, err error) {
	labels, err := sh.Line("", "docker", "container", "inspect", "-f",
		`{{index .Config.Labels "`+labelRun+`"}}|{{index .Config.Labels "`+labelOwns+`"}}|{{index .Config.Labels "`+labelNetwork+`"}}`, name)
	if err != nil {
		return "", false, "", err
	}
	parts := strings.SplitN(strings.ReplaceAll(labels, "<no value>", ""), "|", 3)
	return parts[0], parts[1] == "true", parts[2], nil
}

func removeSensor(name string) error {
	if _, err := sh.Out("", nil, "docker", "stop", "-t", "30", name); err != nil {
		return err
	}
	_, err := sh.Out("", nil, "docker", "rm", name)
	return err
}

// sensors lists this host's sensor containers by their run label.
func sensors() ([]string, error) {
	out, err := sh.Out("", nil, "docker", "ps", "-a", "--filter", "label="+labelRun, "--format", "{{.Names}}")
	return strings.Fields(out), err
}

// NotRunning is what Status reports without a sensor.
const NotRunning = "not running"

// Status is one line per running sensor, oracle and refresh timer.
func Status() (string, error) {
	if unitActive(nativeUnit) {
		return statusNative()
	}
	names, err := sensors()
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return NotRunning, nil
	}
	var lines []string
	for _, name := range names {
		line, err := sh.Line("", "docker", "container", "inspect", "-f",
			"{{.Name}} running={{.State.Running}} restarts={{.RestartCount}} since={{.State.StartedAt}} run={{index .Config.Labels \""+labelRun+"\"}}", name)
		if err != nil {
			return "", err
		}
		lines = append(lines, strings.TrimPrefix(line, "/"))
	}
	if unitActive(oracleUnit) {
		lines = append(lines, "oracle running")
	}
	if unitActive(refreshUnit + ".timer") {
		lines = append(lines, "refresh every rotation")
	}
	return strings.Join(lines, "\n"), nil
}
