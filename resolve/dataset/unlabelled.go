package dataset

import (
	_ "embed"
	"fmt"
	"strconv"
	"time"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed unlabelled.sql
var unlabelledQuery string

// LoadUnlabelled keeps only the first handshake per host, window and feature
// values, as Deduplicate would, so a long site run's repeats skip memory.
func LoadUnlabelled(runDirectory string, window time.Duration) ([]model.Observation, error) {
	var handshakes []handshake
	queryValues := []duckdb.Variable{
		{Name: "ssl", Value: run.SSL},
		{Name: "window_seconds", Value: strconv.FormatFloat(window.Seconds(), 'f', -1, 64)},
	}
	if err := duckdb.JSON(runDirectory, duckdb.Script(queryValues, unlabelledQuery), &handshakes); err != nil {
		return nil, fmt.Errorf("%s: %w (run 'tlsinv process' first)", runDirectory, err)
	}

	observations := make([]model.Observation, len(handshakes))
	for i, unlabelled := range handshakes {
		observations[i] = unlabelled.observation("")
	}

	return observations, nil
}
