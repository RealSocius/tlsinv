// Package model holds the types of an evaluation.
package model

// Machine is one host address and the time it is valid.
//
// From and To (Unix seconds) are set only for containers and unset at the run's ends.
type Machine struct {
	Name string   `json:"name"`
	IP   string   `json:"ip"`
	From *float64 `json:"valid_from,omitempty"`
	To   *float64 `json:"valid_to,omitempty"`
}
