// Package remote runs the functions of remote.sh on a server.
package remote

import (
	_ "embed"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

// On an ssh server tlsinv lives at one fixed place, with the DuckDB CLI it
// queries with next to it; its runs are at Server.Runs.
const (
	remoteDirectory = "/opt/tlsinv"
	remoteBinary    = remoteDirectory + "/tlsinv"
)

//go:embed remote.sh
var remoteLibrary string

// Script is remote.sh with its variables set for the server, followed by the
// calls given, one per line.
func Script(server *model.Server, calls ...string) string {
	workers := ""
	if server.Workers > 0 {
		workers = strconv.Itoa(server.Workers)
	}

	variables := []string{
		"runs=" + shell.Quote(server.Runs),
		"install_directory=" + shell.Quote(remoteDirectory),
		"binary=" + shell.Quote(remoteBinary),
		"workers=" + shell.Quote(workers),
		"run_pattern=" + shell.Quote(run.RunDirectoryPattern),
		"raw=" + shell.Quote(run.Raw),
		"checksums=" + shell.Quote(run.Checksums),
		"recording_marker=" + shell.Quote(run.RecordingMarker),
		"sensor_image=" + shell.Quote(docker.SensorImage),
		"verify_image=" + shell.Quote(docker.VerifyImage),
	}

	return strings.Join(variables, "\n") + "\n" + remoteLibrary + strings.Join(calls, "\n") + "\n"
}

// FunctionCall is one call of a remote.sh function, its arguments quoted.
func FunctionCall(function string, arguments ...string) string {
	call := function
	for _, argument := range arguments {
		call += " " + shell.Quote(argument)
	}

	return call
}
