package remote

import (
	"bytes"
	"io"

	"github.com/RealSocius/tlsinv/internal/server/model"
)

// Stream runs one function of remote.sh over ssh and hands its stdout to read
// as it arrives.
func Stream(server *model.Server, read func(io.Reader) error, function string, arguments ...string) error {
	command := Command(server, function, arguments...)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}

	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return err
	}

	readErr := read(stdout)
	if err := command.Wait(); err != nil {
		return CommandError(server, err, &stderr)
	}

	return readErr
}
