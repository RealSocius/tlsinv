package labels

import (
	"io"

	"github.com/RealSocius/tlsinv/evaluate/model"
	"github.com/RealSocius/tlsinv/run"
)

// Machines is the run's hosts: meta.json's machines, else its container maps.
// Addresses that change container between two maps are reported to warnings.
func Machines(recording run.Run, warnings io.Writer) ([]model.Machine, error) {
	var meta struct {
		Machines []model.Machine `json:"machines"`
	}
	if err := recording.ReadMeta(&meta); err != nil {
		return nil, err
	}

	if len(meta.Machines) > 0 {
		return meta.Machines, nil
	}

	return containerMachines(recording, warnings)
}
