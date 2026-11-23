package results

import (
	"maps"
	"math"
)

// withFields copies base and sets fields on the copy.
func withFields(base, fields map[string]any) map[string]any {
	row := maps.Clone(base)
	maps.Copy(row, fields)

	return row
}

// nanToNil turns NaN, which JSON cannot hold, into null.
func nanToNil(value float64) any {
	if math.IsNaN(value) {
		return nil
	}

	return value
}
