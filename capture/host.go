package capture

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// networkPrefix names a Docker network instead of an interface: the sensor
// then records on its bridge, where containers appear with their own
// addresses before the host rewrites them to its own.
const networkPrefix = "docker:"

// The oracle on a host is a transient systemd unit, like the native sensor:
// restarted after a crash, gone when stopped.
const oracleUnit = "tlsinv-oracle"

// StartAll records on several interfaces of this host into one site run of
// its own, one sensor per interface, named after it or after its Docker
// network. With Docker networks the run gets a map of their containers at
// start, at every rotation (Refresh) and at stop, since a redeploy gives
// containers new addresses. With oracle it also records which process opened
// each connection.
func StartAll(specs []string, opts Options, oracle bool) (run.Run, error) {
	if opts.Native || opts.Into != "" {
		return run.Run{}, fmt.Errorf("several interfaces record with the sensor container into a run of their own")
	}
	sensors := map[string]string{}
	var names, networks []string
	for _, spec := range specs {
		name, iface := spec, spec
		if pattern, ok := strings.CutPrefix(spec, networkPrefix); ok {
			var err error
			if name, iface, err = resolveNetwork(pattern); err != nil {
				return run.Run{}, err
			}
			networks = append(networks, name)
		}
		if _, dup := sensors[name]; dup {
			return run.Run{}, fmt.Errorf("%s is given twice", name)
		}
		sensors[name] = iface
		names = append(names, name)
	}
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return run.Run{}, fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}
	r, err := newSiteRun(Meta{Interface: strings.Join(specs, " "), Sensors: sensors, Oracle: oracle,
		SensorImage: image, PcapSample: opts.Sample})
	if err != nil {
		return r, err
	}
	if len(networks) > 0 {
		if err := mapContainers(r, networks); err != nil {
			return r, err
		}
	}
	for _, name := range names {
		o := opts
		o.Into, o.As, o.network, o.ownsRun = r.Dir, name, slices.Contains(networks, name), true
		if _, err := Start(sensors[name], o); err != nil {
			return r, fmt.Errorf("sensor %s: %w (tlsinv capture stop ends the rest)", name, err)
		}
	}
	if len(networks) > 0 {
		if err := startRefresh(r, opts); err != nil {
			return r, err
		}
	}
	if oracle {
		return r, startOracle(r)
	}
	return r, nil
}

// Refresh runs every rotation while a run records Docker networks. It maps
// their containers again, so every handshake can be attributed with the map
// of its own time. A network that newly matches a pattern given at start (the
// other blue/green slot) gets a sensor; the sensor of a network that is gone
// stops, so the sensors stay one per live network.
func Refresh(opts Options) error {
	names, err := sensors()
	if err != nil {
		return err
	}
	recording := map[string]map[string]string{}
	for _, name := range names {
		labels, err := sh.Line("", "docker", "container", "inspect", "-f",
			`{{index .Config.Labels "`+labelRun+`"}}|{{index .Config.Labels "`+labelOwns+`"}}|{{index .Config.Labels "`+labelNetwork+`"}}`, name)
		if err != nil {
			return err
		}
		parts := strings.SplitN(strings.ReplaceAll(labels, "<no value>", ""), "|", 3)
		if parts[1] == "true" && parts[2] != "" {
			if recording[parts[0]] == nil {
				recording[parts[0]] = map[string]string{}
			}
			recording[parts[0]][parts[2]] = name
		}
	}
	listed, err := sh.Out("", nil, "docker", "network", "ls", "--filter", "driver=bridge", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	live := strings.Fields(listed)
	for dir, sensorOf := range recording {
		r := run.Run{Dir: dir}
		for network, name := range sensorOf {
			if slices.Contains(live, network) {
				continue
			}
			fmt.Printf("network %s is gone, stopping %s\n", network, name)
			if _, err := sh.Out("", nil, "docker", "stop", "-t", "30", name); err != nil {
				return err
			}
			if _, err := sh.Out("", nil, "docker", "rm", name); err != nil {
				return err
			}
			delete(sensorOf, network)
		}
		var meta struct{ Interface string }
		if err := r.ReadMeta(&meta); err != nil {
			return err
		}
		for _, spec := range strings.Fields(meta.Interface) {
			pattern, ok := strings.CutPrefix(spec, networkPrefix)
			if !ok {
				continue
			}
			for _, network := range live {
				if matched, _ := filepath.Match(pattern, network); !matched || sensorOf[network] != "" {
					continue
				}
				bridge, err := bridgeOf(network)
				if err != nil {
					return err
				}
				fmt.Printf("network %s matches %s, starting a sensor\n", network, pattern)
				o := opts
				o.Into, o.As, o.network, o.ownsRun = dir, network, true, true
				if _, err := Start(bridge, o); err != nil {
					return fmt.Errorf("sensor %s: %w", network, err)
				}
				sensorOf[network] = sensorName(network)
			}
		}
		var networks []string
		for network := range sensorOf {
			networks = append(networks, network)
		}
		sort.Strings(networks)
		if err := mapContainers(r, networks); err != nil {
			return err
		}
	}
	return nil
}

// The refresh is a transient systemd timer, like the oracle a unit of its
// own: it outlives the command that started it and ends with capture stop.
const refreshUnit = "tlsinv-refresh"

func startRefresh(r run.Run, opts Options) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	every := opts.Rotate.String()
	args := []string{"--unit=" + refreshUnit, "--description=tlsinv refresh " + r.Dir,
		"--on-active=" + every, "--on-unit-active=" + every, self, "capture", "refresh", "--rotate", every}
	if s := opts.Sample; s != nil {
		args = append(args, "--sample-every", time.Duration(s.Every).String(), "--sample-for", time.Duration(s.For).String())
	}
	_, err = sh.Out("", nil, "systemd-run", args...)
	return err
}

// stopRefresh also stops a refresh in progress, so none starts a sensor into
// a run that is being stopped.
func stopRefresh() error {
	if !refreshActive() {
		return nil
	}
	if _, err := sh.Out("", nil, "systemctl", "stop", refreshUnit+".timer"); err != nil {
		return err
	}
	if state, err := sh.Line("", "systemctl", "is-active", refreshUnit+".service"); err != nil || state != "active" {
		return nil
	}
	_, err := sh.Out("", nil, "systemctl", "stop", refreshUnit+".service")
	return err
}

func refreshActive() bool {
	state, err := sh.Line("", "systemctl", "is-active", refreshUnit+".timer")
	return err == nil && state == "active"
}

// resolveNetwork finds the one Docker network matching pattern, such as
// app_default_* for whichever blue/green slot is live, and its
// bridge.
func resolveNetwork(pattern string) (name, bridge string, err error) {
	out, err := sh.Out("", nil, "docker", "network", "ls", "--filter", "driver=bridge", "--format", "{{.Name}}")
	if err != nil {
		return "", "", err
	}
	var matches []string
	for _, n := range strings.Fields(out) {
		if ok, _ := filepath.Match(pattern, n); ok {
			matches = append(matches, n)
		}
	}
	if len(matches) != 1 {
		return "", "", fmt.Errorf("docker network %q matches %d networks: %v", pattern, len(matches), matches)
	}
	bridge, err = bridgeOf(matches[0])
	return matches[0], bridge, err
}

func bridgeOf(network string) (string, error) {
	bridge, err := sh.Line("", "docker", "network", "inspect", "-f", `{{index .Options "com.docker.network.bridge.name"}}`, network)
	if err != nil || bridge != "" {
		return bridge, err
	}
	id, err := sh.Line("", "docker", "network", "inspect", "-f", "{{.Id}}", network)
	if err != nil {
		return "", err
	}
	return "br-" + id[:12], nil
}

// mapContainers writes the networks' containers and their addresses into
// raw/containers.<UTC>.json, and the image of every container of the host
// into raw/images.<UTC>.jsonl.
// A network removed while recording (a blue/green switch) is left out; its
// containers are in the map written at start.
func mapContainers(r run.Run, networks []string) error {
	listed, err := sh.Out("", nil, "docker", "network", "ls", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	var present []string
	for _, n := range networks {
		if slices.Contains(strings.Fields(listed), n) {
			present = append(present, n)
		} else {
			fmt.Fprintf(os.Stderr, "network %s no longer exists, left out of the container map\n", n)
		}
	}
	if len(present) == 0 {
		return nil
	}
	out, err := sh.Out("", nil, "docker", append([]string{"network", "inspect"}, present...)...)
	if err != nil {
		return err
	}
	images, err := sh.Out("", nil, "docker", "ps", "--no-trunc", "--format", `{"name":{{json .Names}},"image":{{json .Image}},"id":{{json .ID}},"created":{{json .CreatedAt}}}`)
	if err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	if err := os.WriteFile(r.Path("raw", "images."+stamp+".jsonl"), []byte(images), 0o644); err != nil {
		return err
	}
	return os.WriteFile(r.Path("raw", "containers."+stamp+".json"), []byte(out), 0o644)
}

func startOracle(r run.Run) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	_, err = sh.Out("", nil, "systemd-run", "--unit="+oracleUnit, "--description=tlsinv oracle "+r.Dir,
		"--property=Restart=always", "--property=StandardOutput=append:"+r.Path("raw", host+".oracle.json"),
		"--property=StandardError=append:"+r.Path("live", "oracle.err"), self, "oracle")
	return err
}

func oracleActive() bool {
	state, err := sh.Line("", "systemctl", "is-active", oracleUnit)
	return err == nil && state == "active"
}

// sensorName is the container of a sensor: one per host, or one per
// interface when several record into one run.
func sensorName(as string) string {
	if as == "" {
		return docker.Sensor
	}
	return docker.Sensor + "-" + strings.NewReplacer("/", "-", ":", "-").Replace(as)
}
