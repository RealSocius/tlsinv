package dataset

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/resolve/model"
)

// Deduplicate folds repeats of one host, label and feature values within one
// window into the first: one piece of evidence per window, not hundreds.
func Deduplicate(observations []model.Observation, features []int, window time.Duration) []model.Observation {
	seen := map[string]bool{}
	var kept []model.Observation
	for _, connection := range observations {
		key := foldKey(connection, features, window)
		if seen[key] {
			continue
		}

		seen[key] = true
		kept = append(kept, connection)
	}

	return kept
}

// foldKey joins host, label, window index and the feature values; observations
// with the same key are repeats.
func foldKey(connection model.Observation, features []int, window time.Duration) string {
	windowIndex := int64(math.Floor(connection.Time / window.Seconds()))

	return strings.Join([]string{
		connection.Host,
		connection.Label,
		strconv.FormatInt(windowIndex, 10),
		connection.FeatureKey(features),
	}, "\x00")
}
