// Package server is the configuration of the servers tlsinv captures on and
// everything done to them: deploy, capture control, sync.
package server

import (
	"io"

	"github.com/RealSocius/tlsinv/internal/server/control"
	"github.com/RealSocius/tlsinv/internal/server/deploy"
	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/preflight"
	"github.com/RealSocius/tlsinv/internal/server/remote"
	"github.com/RealSocius/tlsinv/internal/server/transfer"
)

// Connection types: local runs are a directory on this machine; for ssh,
// Target is a host from ~/.ssh/config, jump hosts included.
const (
	ConnectionLocal = model.ConnectionLocal
	ConnectionSSH   = model.ConnectionSSH
)

// PcapCountFile holds, in the cache, how many pcaps the run has on the
// server, since the pcaps themselves are not copied.
const PcapCountFile = transfer.PcapCountFile

type (
	Config     = model.Config
	Server     = model.Server
	Connection = model.Connection
	Capture    = model.Capture
	PcapSample = model.PcapSample
	Check      = model.Check
)

// LoadConfig reads the configuration; when none exists yet it returns an
// empty one, so a first start opens the server list instead of failing.
func LoadConfig() (*Config, error) { return model.LoadConfig() }

// LinuxBinary is the linux/amd64 tlsinv to deploy: $TLSINV_LINUX, or
// tlsinv-linux-amd64 next to this binary.
func LinuxBinary() (string, error) { return deploy.LinuxBinary() }

// Deploy installs the linux/amd64 tlsinv binary given and, if missing,
// builds the sensor image on the server.
func Deploy(server *Server, binary string, progress io.Writer) error {
	return deploy.Deploy(server, binary, progress)
}

// Remove takes tlsinv off a server: the sensor, its images, the binaries.
// The runs stay: they are data, and deleting them is a separate decision.
func Remove(server *Server, progress io.Writer) error { return deploy.Remove(server, progress) }

// Test looks at an ssh server without changing anything: can tlsinv reach,
// run and record there.
func Test(server *Server) ([]Check, error) { return preflight.Test(server) }

// PrintChecks writes one line per check and returns how many failed.
func PrintChecks(writer io.Writer, checks []Check) int { return preflight.PrintChecks(writer, checks) }

// Start starts the sensor on an ssh server and returns what it printed.
func Start(server *Server) (string, error) { return control.Start(server) }

// Stop stops the sensor on an ssh server.
func Stop(server *Server) error { return control.Stop(server) }

// Status is the sensor state on an ssh server.
func Status(server *Server) (string, error) { return control.Status(server) }

// Sync processes new pcaps and copies each run's meta.json and derived
// tables into the local cache.
//
// Steps:
//   - A capture host with a processing server first has its completed pcaps
//     sealed and copied there.
//   - The processing server processes every run.
//   - The cache gets the cached files and the pcap counts.
func Sync(config *Config, server *Server, progress io.Writer) error {
	return transfer.Sync(config, server, progress)
}

// RemoteStep runs one pipeline step where the server's runs are processed,
// then refreshes the cache.
func RemoteStep(config *Config, server *Server, runID string, step string, arguments ...string) (string, error) {
	return transfer.RemoteStep(config, server, runID, step, arguments...)
}

// Run executes a shell script on an ssh server and returns its stdout.
func Run(server *Server, script string) (string, error) { return remote.Run(server, script) }

// LastLine is the last line of text, such as the summary of a transcript.
func LastLine(text string) string { return remote.LastLine(text) }
