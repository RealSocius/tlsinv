package dataset

import "github.com/RealSocius/tlsinv/resolve/model"

// handshake is one row of the Load or LoadUnlabelled query.
type handshake struct {
	Time                       float64 `json:"ts"`
	Host, JA4, JA4S, Port, SNI string
}

// labelledHandshake is a handshake and the program that opened it.
type labelledHandshake struct {
	handshake
	Program string `json:"comm"`
}

func (row handshake) observation(label string) model.Observation {
	return model.Observation{
		Host:     row.Host,
		Time:     row.Time,
		Label:    label,
		Features: [model.FeatureCount]string{row.JA4, row.JA4S, row.Port, row.SNI},
	}
}
