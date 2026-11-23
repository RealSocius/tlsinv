package pipeline

import (
	"io"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// Location is where a server's runs are, on this machine or behind ssh; every
// difference between the two goes through it.
type Location interface {
	// DataDirectory is where the server's runs can be read on this machine.
	DataDirectory() string
	PcapCount(recording run.Run) (int, error)
	RunStep(config *server.Config, recording run.Run, step Step, expected []string) (string, error)
	// Refresh brings the server's processed data up to date.
	Refresh(config *server.Config, progress io.Writer) error
	// LiveLogs lists the live logs of recording runs: <run>/live/ssl.log for a
	// site run, <run>/live/<sensor>/ssl.log for a shared one.
	LiveLogs() ([]LiveLog, error)
	// ReadLiveLog returns the bytes of a live log from offset up to size.
	ReadLiveLog(logPath string, offset, size int64) ([]byte, error)
}

// LiveLog is one live ssl.log of a recording run, relative to Server.Runs.
type LiveLog struct {
	Path string
	Size int64
}

// LocationOf chooses the server's Location by its connection type.
func LocationOf(dataServer *server.Server) Location {
	if dataServer.Connection.Type == server.ConnectionSSH {
		return sshLocation{server: dataServer}
	}

	return localLocation{server: dataServer}
}
