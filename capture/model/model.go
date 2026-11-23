// Package model holds the types of a capture: its options and the metadata
// of the run it opens.
package model

import (
	"strconv"
	"time"

	"github.com/RealSocius/tlsinv/run"
)

const (
	DefaultRotate = 5 * time.Minute
	NotRunning    = "not running"

	// NetworkPrefix records a Docker network's bridge, before NAT.
	NetworkPrefix = "docker:"
)

// SensorOptions configures a sensor.
//
// Fields:
//   - Into, As: record into an open run (see run.Open) as sensor As, so
//     several sensors share one run; empty Into opens a site run.
//   - Rotate: how often a pcap is closed and can be processed.
//   - Native: the host's tcpdump under systemd; no Docker, no live Zeek.
//   - Sample: pcap windows; nil means continuous capture.
type SensorOptions struct {
	Into   string
	As     string
	Rotate time.Duration
	Native bool
	Sample *PcapSample
}

// PcapSample limits pcaps to one window per interval, at a random offset.
//
// Fields:
//   - Every: the interval.
//   - For: the window length.
//   - Offset: how the offset is drawn, for meta.json.
type PcapSample struct {
	Every  Duration `json:"every"`
	For    Duration `json:"for"`
	Offset string   `json:"offset"`
}

// Duration marshals as text such as 5m0s.
type Duration time.Duration

// RunMetadata is the meta.json of a run the sensor opened.
//
// Fields:
//   - Sensors: sensor name to interface, for several interfaces.
//   - Oracle: whether the host's oracle recorded alongside.
//   - Tcpdump: the tcpdump version of a native sensor.
type RunMetadata struct {
	run.Header
	Interface   string            `json:"interface"`
	SensorImage string            `json:"sensor_image,omitempty"`
	PcapSample  *PcapSample       `json:"pcap_sample,omitempty"`
	Sensors     map[string]string `json:"sensors,omitempty"`
	Oracle      bool              `json:"oracle,omitempty"`
	Tcpdump     string            `json:"tcpdump,omitempty"`
	Host        string            `json:"host"`
	Kernel      string            `json:"kernel"`
}

// NewPcapSample returns nil for no sampling.
func NewPcapSample(every, window time.Duration) *PcapSample {
	if every == 0 && window == 0 {
		return nil
	}

	return &PcapSample{Every: Duration(every), For: Duration(window), Offset: "random per interval"}
}

func (duration Duration) MarshalText() ([]byte, error) {
	return []byte(time.Duration(duration).String()), nil
}

// Seconds formats duration for tcpdump and Zeek, which take whole seconds.
func Seconds(duration time.Duration) string { return strconv.Itoa(int(duration.Seconds())) }
