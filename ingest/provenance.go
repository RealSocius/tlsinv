package ingest

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

// provenance is derived/provenance.json, the sensor build behind derived/.
//
// Fields:
//   - Image: the sensor image ID.
//   - Versions: the lines of zeek --version and zkg list.
type provenance struct {
	Image    string   `json:"image"`
	Versions []string `json:"versions"`
}

// checkProvenance records the sensor build on the first run and refuses any other later,
// so a JA4 difference between two hours is never an artefact of reprocessing.
func checkProvenance(recording run.Run) error {
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}

	versions, err := shell.Out("", nil, "docker", "run", "--rm", docker.SensorImage, "sh", "-c", "zeek --version; zkg list")
	if err != nil {
		return err
	}

	current := provenance{Image: image, Versions: strings.Split(strings.TrimSpace(versions), "\n")}
	path := recording.Path(run.Provenance)
	recordedJSON, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return run.WriteJSON(path, current)
	}
	if err != nil {
		return err
	}

	var recorded provenance
	if err := json.Unmarshal(recordedJSON, &recorded); err != nil {
		return err
	}

	if !reflect.DeepEqual(recorded, current) {
		return fmt.Errorf("%s/"+run.Derived+" was built by another sensor image; delete "+run.Derived+"/ to rebuild", recording.Directory)
	}

	return nil
}
