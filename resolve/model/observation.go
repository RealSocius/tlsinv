// Package model holds the types of a resolver evaluation: observations, the
// split, the options and the saved model.
package model

import "strings"

const (
	FeatureJA4 = iota
	FeatureJA4S
	FeaturePort
	FeatureSNI
	FeatureCount
)

var FeatureNames = [FeatureCount]string{"ja4", "ja4s", "port", "sni"}

// Observation is one connection: where it came from, when, what the sensor
// saw and what the oracle says opened it.
//
// Fields:
//   - Time: seconds since the epoch.
//   - Features: indexed by FeatureJA4 … FeatureSNI.
type Observation struct {
	Host     string               `json:"host"`
	Time     float64              `json:"t"`
	Label    string               `json:"label"`
	Features [FeatureCount]string `json:"features"`
}

// FeatureKey joins the values of the given features; equal keys mean equal values.
func (connection Observation) FeatureKey(features []int) string {
	values := make([]string, len(features))
	for i, feature := range features {
		values[i] = connection.Features[feature]
	}

	return strings.Join(values, "\x00")
}
