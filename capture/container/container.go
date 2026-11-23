// Package container runs the sensor container: Zeek and tcpdump in one
// image, driven by sensor.sh.
package container

import (
	_ "embed"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

//go:embed Dockerfile
var Dockerfile []byte

//go:embed sensor.sh
var sensorScript string

// Mount is where the run directory appears inside the container.
const Mount = "/run"

// Labels let stop find a sensor's run and network.
const (
	labelRun     = "tlsinv.run"
	labelOwns    = "tlsinv.owns-run"
	labelNetwork = "tlsinv.network"
)

type Labels struct {
	Run     string
	OwnsRun bool
	Network string
}

// Name is one per host, or one per interface of a shared run.
func Name(sensor string) string {
	if sensor == "" {
		return docker.Sensor
	}

	return docker.Sensor + "-" + strings.NewReplacer("/", "-", ":", "-").Replace(sensor)
}

// Run starts the sensor container.
//
// Flags:
//   - --restart unless-stopped: a crash costs the gap until Docker restarts
//     the sensor; the gap stays visible in the file names.
//   - --network host, NET_RAW, NET_ADMIN: tcpdump and Zeek read the host's
//     interfaces.
func Run(name string, labels Labels, environment []string) error {
	arguments := []string{
		"run", "-d", "--name", name,
		"--restart", "unless-stopped",
		"--label", labelRun + "=" + labels.Run,
		"--label", labelOwns + "=" + strconv.FormatBool(labels.OwnsRun),
		"--label", labelNetwork + "=" + labels.Network,
		"--network", "host", "--cap-add", "NET_RAW", "--cap-add", "NET_ADMIN",
		"-v", labels.Run + ":" + Mount,
	}

	for _, variable := range environment {
		arguments = append(arguments, "-e", variable)
	}

	arguments = append(arguments, docker.SensorImage, "bash", "-c", sensorScript)

	_, err := shell.Out("", nil, "docker", arguments...)
	return err
}

func List() ([]string, error) {
	containerNames, err := shell.Out("", nil, "docker", "ps", "-a", "--filter", "label="+labelRun, "--format", "{{.Names}}")
	return strings.Fields(containerNames), err
}

func LabelsOf(name string) (Labels, error) {
	labelFormat := `{{index .Config.Labels "` + labelRun + `"}}|` +
		`{{index .Config.Labels "` + labelOwns + `"}}|` +
		`{{index .Config.Labels "` + labelNetwork + `"}}`

	joinedLabels, err := shell.Line("", "docker", "container", "inspect", "-f", labelFormat, name)
	if err != nil {
		return Labels{}, err
	}

	labelValues := strings.SplitN(strings.ReplaceAll(joinedLabels, "<no value>", ""), "|", 3)
	return Labels{Run: labelValues[0], OwnsRun: labelValues[1] == "true", Network: labelValues[2]}, nil
}

// Status is one line on the container's state and run.
func Status(name string) (string, error) {
	statusFormat := "{{.Name}} running={{.State.Running}} restarts={{.RestartCount}} since={{.State.StartedAt}}" +
		` run={{index .Config.Labels "` + labelRun + `"}}`

	statusLine, err := shell.Line("", "docker", "container", "inspect", "-f", statusFormat, name)
	return strings.TrimPrefix(statusLine, "/"), err
}

// Remove stops with SIGTERM, so tcpdump flushes its last pcap.
func Remove(name string) error {
	if _, err := shell.Out("", nil, "docker", "stop", "-t", "30", name); err != nil {
		return err
	}

	_, err := shell.Out("", nil, "docker", "rm", name)
	return err
}
