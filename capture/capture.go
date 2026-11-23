// Package capture runs the passive sensor on a host. See README.md.
//
// Outputs:
//   - Zeek records of every port, the evidence of what was seen.
//   - TCP/443 pcaps, continuous or sampled, for independent recomputation.
package capture

import (
	"io"
	"strings"

	"github.com/RealSocius/tlsinv/capture/lifecycle"
	"github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/run"
)

// Start records sources, one sensor each.
//
// Sources:
//   - <interface>: Sensor named after the interface.
//   - docker:<pattern>: Sensor named after the one matching network; its
//     containers are remapped at start, every rotation and stop.
//
// Runs:
//   - One plain interface without oracle: a site run of its own, or the open
//     run options.Into.
//   - Anything else: one site run for every source; with oracle, it also
//     records which process opened each connection.
func Start(sources []string, options model.SensorOptions, oracle bool, progress io.Writer) (run.Run, error) {
	if len(sources) == 1 && !oracle && !strings.HasPrefix(sources[0], model.NetworkPrefix) {
		return lifecycle.Start(sources[0], options)
	}

	return lifecycle.StartAll(sources, options, oracle, progress)
}

// Refresh reconciles sensors with the run's Docker networks.
//
// On each rotation:
//   - Stop sensors for networks that disappeared.
//   - Start sensors for newly matching networks (the other blue/green slot).
//   - Remap containers for time-accurate handshake attribution.
//
// This keeps one sensor per live network.
func Refresh(options model.SensorOptions, progress io.Writer) error {
	return lifecycle.Refresh(options, progress)
}

// Stop stops every sensor of this host and seals the runs they opened.
// A shared run ends with 'tlsinv run seal'.
func Stop(progress io.Writer) error { return lifecycle.Stop(progress) }

// Status is one line per running sensor, oracle and refresh timer.
func Status() (string, error) { return lifecycle.Status() }
