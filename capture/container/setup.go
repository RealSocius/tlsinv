package container

import (
	_ "embed"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed sensor.zeek
var zeekPolicy string

// recordStreams are kept; Zeek deletes every other log at rotation.
var recordStreams = []string{run.StreamSSL, run.StreamCaptureLoss, run.StreamHTTP}

type Directories struct{ Pcaps, Live, Records string }

func DirectoriesOf(sensor string) Directories {
	return Directories{
		Pcaps:   run.PcapDirectory(sensor),
		Live:    run.LiveDirectory(sensor),
		Records: run.RecordDirectory(sensor),
	}
}

func (directories Directories) Create(recording run.Run) error {
	for _, directory := range []string{directories.Pcaps, directories.Live, directories.Records} {
		if err := os.MkdirAll(recording.Path(directory), 0o755); err != nil {
			return err
		}
	}

	return nil
}

// WritePolicy seals the policy, so a run keeps the one it was recorded with.
func WritePolicy(recording run.Run, records string, rotate time.Duration) (string, error) {
	policyText := strings.NewReplacer(
		"{{.Seconds}}", model.Seconds(rotate),
		"{{.Dir}}", path.Join(Mount, records),
		"{{.Streams}}", `"`+strings.Join(recordStreams, `", "`)+`"`,
	).Replace(zeekPolicy)

	policy := path.Join(records, "sensor.zeek")
	if err := os.WriteFile(recording.Path(policy), []byte(policyText), 0o644); err != nil {
		return "", err
	}

	return policy, recording.Seal(policy)
}

// Environment returns the parameters of sensor.sh.
func Environment(
	device string,
	directories Directories,
	policy string,
	rotate time.Duration,
	sample *model.PcapSample,
) []string {
	environment := []string{
		"TZ=UTC",
		"INTERFACE=" + device,
		"PCAPS=" + path.Join(Mount, directories.Pcaps),
		"LIVE=" + path.Join(Mount, directories.Live),
		"RECORDS=" + path.Join(Mount, directories.Records),
		"POLICY=" + path.Join(Mount, policy),
		"ROTATE=" + model.Seconds(rotate),
		"STREAMS=" + strings.Join(recordStreams, " "),
	}

	// tcpdump -W counts files, so the window becomes whole rotations.
	if sample != nil {
		window := time.Duration(sample.For)
		files := (window + rotate - 1) / rotate
		environment = append(environment,
			"SAMPLE_EVERY="+model.Seconds(time.Duration(sample.Every)),
			"SAMPLE_FOR="+model.Seconds(window),
			"SAMPLE_FILES="+strconv.Itoa(int(files)),
		)
	}

	return environment
}
