package pipeline

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// localLocation is a server whose runs are a directory on this machine.
type localLocation struct {
	server *server.Server
}

func (location localLocation) DataDirectory() string { return location.server.Runs }

func (location localLocation) PcapCount(recording run.Run) (int, error) {
	pcaps, err := recording.Pcaps()
	return len(pcaps), err
}

func (location localLocation) RunStep(_ *server.Config, recording run.Run, step Step, expected []string) (string, error) {
	var stepOutput bytes.Buffer
	err := RunLocal(recording, step, expected, &stepOutput)

	return stepOutput.String(), err
}

// Refresh processes the runs still recording.
func (location localLocation) Refresh(config *server.Config, progress io.Writer) error {
	return processRecording(config, location.server, progress)
}

func (location localLocation) LiveLogs() ([]LiveLog, error) {
	var liveLogs []LiveLog
	for _, pattern := range []string{"*/" + run.LiveDirectory("") + "/ssl.log", "*/" + run.LiveDirectory("*") + "/ssl.log"} {
		matching, err := location.recordingLogs(pattern)
		if err != nil {
			return nil, err
		}

		liveLogs = append(liveLogs, matching...)
	}

	return liveLogs, nil
}

// recordingLogs lists the logs matching pattern whose run is still recording.
func (location localLocation) recordingLogs(pattern string) ([]LiveLog, error) {
	runs := location.server.Runs
	matches, err := filepath.Glob(filepath.Join(runs, pattern))
	if err != nil {
		return nil, err
	}

	var liveLogs []LiveLog
	for _, match := range matches {
		relativePath, err := filepath.Rel(runs, match)
		if err != nil {
			return nil, err
		}

		runDirectory, _, _ := strings.Cut(relativePath, string(filepath.Separator))
		if !(run.Run{Directory: filepath.Join(runs, runDirectory)}).Recording() {
			continue
		}

		fileInfo, err := os.Stat(match)
		if err != nil {
			return nil, err
		}

		liveLogs = append(liveLogs, LiveLog{filepath.ToSlash(relativePath), fileInfo.Size()})
	}

	return liveLogs, nil
}

func (location localLocation) ReadLiveLog(logPath string, offset, size int64) ([]byte, error) {
	file, err := os.Open(filepath.Join(location.server.Runs, logPath))
	if err != nil {
		return nil, err
	}
	defer file.Close()

	unread := make([]byte, size-offset)
	_, err = file.ReadAt(unread, offset)
	if err == io.EOF {
		err = nil
	}

	return unread, err
}
