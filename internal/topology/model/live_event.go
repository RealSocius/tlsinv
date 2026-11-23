package model

import "time"

// LiveEvent is one handshake from a sensor's live Zeek, seconds after it
// happened. It is for watching, not for evaluation: only the pcaps are sealed.
type LiveEvent struct {
	Time     time.Time   `json:"time"`
	Server   string      `json:"server"`
	From     string      `json:"from"`
	FromPort int         `json:"from_port"`
	FromName string      `json:"from_name"`
	To       string      `json:"to"`
	ToName   string      `json:"to_name"`
	Port     int         `json:"port"`
	SNI      string      `json:"sni"`
	JA4      string      `json:"ja4"`
	Client   Fingerprint `json:"client"`
}
