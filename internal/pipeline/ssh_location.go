package pipeline

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tool/shell"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed remote_logs.sh
var remoteLogsScript string

// sshLocation is a server reached over ssh; this machine holds only the cache
// a sync fills.
type sshLocation struct {
	server *server.Server
}

func (location sshLocation) DataDirectory() string { return location.server.CacheDirectory() }

// PcapCount reads the count the last sync left, since the pcaps stay on the
// server; none means zero.
func (location sshLocation) PcapCount(recording run.Run) (int, error) {
	syncedCount, err := os.ReadFile(recording.Path(server.PcapCountFile))
	if os.IsNotExist(err) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	return strconv.Atoi(strings.TrimSpace(string(syncedCount)))
}

func (location sshLocation) RunStep(config *server.Config, recording run.Run, step Step, expected []string) (string, error) {
	return server.RemoteStep(config, location.server, recording.ID(), string(step), expected...)
}

// Refresh syncs the server.
func (location sshLocation) Refresh(config *server.Config, progress io.Writer) error {
	return server.Sync(config, location.server, progress)
}

func (location sshLocation) LiveLogs() ([]LiveLog, error) {
	listing, err := server.Run(location.server, strings.Join([]string{
		"sh -c",
		shell.Quote(remoteLogsScript),
		"remote_logs",
		shell.Quote(location.server.Runs),
		shell.Quote(run.RunDirectoryPattern),
		shell.Quote(run.RecordingMarker),
		shell.Quote(run.LiveDirectory("")),
		shell.Quote(run.LiveDirectory("*")),
	}, " "))
	if err != nil {
		return nil, err
	}

	var liveLogs []LiveLog
	for _, listingLine := range strings.Split(strings.TrimSpace(listing), "\n") {
		logPath, sizeText, ok := strings.Cut(listingLine, " ")
		if !ok {
			continue
		}

		size, err := strconv.ParseInt(sizeText, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: listing live logs: %q", location.server.Name, listingLine)
		}

		liveLogs = append(liveLogs, LiveLog{logPath, size})
	}

	return liveLogs, nil
}

func (location sshLocation) ReadLiveLog(logPath string, offset, size int64) ([]byte, error) {
	unread, err := server.Run(location.server, fmt.Sprintf(
		"tail -c +%d %s | head -c %d",
		offset+1,
		shell.Quote(path.Join(location.server.Runs, logPath)),
		size-offset,
	))

	return []byte(unread), err
}
