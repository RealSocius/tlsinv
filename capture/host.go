package capture

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
// start and at stop, since a redeploy gives containers new addresses. With
// oracle it also records which process opened each connection.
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
	if oracle {
		return r, startOracle(r)
	}
	return r, nil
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
	name = matches[0]
	bridge, err = sh.Line("", "docker", "network", "inspect", "-f", `{{index .Options "com.docker.network.bridge.name"}}`, name)
	if err != nil {
		return "", "", err
	}
	if bridge == "" {
		id, err := sh.Line("", "docker", "network", "inspect", "-f", "{{.Id}}", name)
		if err != nil {
			return "", "", err
		}
		bridge = "br-" + id[:12]
	}
	return name, bridge, nil
}

// mapContainers writes the networks' containers and their addresses into
// raw/containers.<UTC>.json.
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
	return os.WriteFile(r.Path("raw", "containers."+time.Now().UTC().Format("20060102T150405Z")+".json"), []byte(out), 0o644)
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
