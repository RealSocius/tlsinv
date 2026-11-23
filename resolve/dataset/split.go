package dataset

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/resolve/model"
	"gopkg.in/yaml.v3"
)

// splitDestination is one part of a split and the observations it collected.
type splitDestination struct {
	name         string
	hosts        []string
	from, until  timeBound
	observations []model.Observation
}

// timeBound is one parsed From or Until of a split part.
//
// Fields:
//   - present: whether the part names the bound at all.
//   - err: the parse error, reported only once an observation reaches the bound.
type timeBound struct {
	present bool
	seconds float64
	err     error
}

// ReadSplit reads a split file and requires its name.
func ReadSplit(path string) (model.Split, error) {
	var split model.Split
	splitYAML, err := os.ReadFile(path)
	if err != nil {
		return split, err
	}

	if err := yaml.Unmarshal(splitYAML, &split); err != nil {
		return split, fmt.Errorf("%s: %w", path, err)
	}

	if split.Name == "" {
		return split, fmt.Errorf("%s: the split needs a name", path)
	}

	return split, nil
}

// ApplySplit divides observations into the three parts and fails if one
// observation would fall into two.
func ApplySplit(split model.Split, observations []model.Observation) (fitPart, calibrationPart, testPart []model.Observation, err error) {
	destinations := []*splitDestination{
		newSplitDestination("fit", split.Fit),
		newSplitDestination("calibrate", split.Calibrate),
		newSplitDestination("test", split.Test),
	}

	for _, connection := range observations {
		partNames, err := assignToParts(destinations, connection)
		if err != nil {
			return nil, nil, nil, err
		}

		if len(partNames) > 1 {
			return nil, nil, nil, fmt.Errorf("split %s: an observation of %s at %.0f is in %s", split.Name, connection.Host, connection.Time, strings.Join(partNames, " and "))
		}
	}

	for _, destination := range destinations {
		if len(destination.observations) == 0 {
			return nil, nil, nil, fmt.Errorf("split %s: the %s part is empty", split.Name, destination.name)
		}
	}

	return destinations[0].observations, destinations[1].observations, destinations[2].observations, nil
}

func newSplitDestination(name string, part model.SplitPart) *splitDestination {
	return &splitDestination{
		name:  name,
		hosts: part.Hosts,
		from:  parseTimeBound(part.From),
		until: parseTimeBound(part.Until),
	}
}

func parseTimeBound(value string) timeBound {
	if value == "" {
		return timeBound{}
	}

	boundTime, err := time.Parse(time.RFC3339, value)

	return timeBound{present: true, seconds: float64(boundTime.UnixNano()) / 1e9, err: err}
}

// assignToParts appends the observation to every part containing it and returns their names.
func assignToParts(destinations []*splitDestination, connection model.Observation) ([]string, error) {
	var partNames []string
	for _, destination := range destinations {
		contained, err := destination.contains(connection)
		if err != nil {
			return nil, err
		}

		if contained {
			destination.observations = append(destination.observations, connection)
			partNames = append(partNames, destination.name)
		}
	}

	return partNames, nil
}

// contains checks the hosts, then From, then Until, and fails on the first
// unparsable bound it reaches.
func (destination *splitDestination) contains(connection model.Observation) (bool, error) {
	if len(destination.hosts) > 0 && !slices.Contains(destination.hosts, connection.Host) {
		return false, nil
	}

	if destination.from.err != nil {
		return false, destination.from.err
	}

	if destination.from.present && connection.Time < destination.from.seconds {
		return false, nil
	}

	if destination.until.err != nil {
		return false, destination.until.err
	}

	if destination.until.present && connection.Time >= destination.until.seconds {
		return false, nil
	}

	return true, nil
}
