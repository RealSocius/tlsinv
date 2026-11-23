package transfer

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

// copyBetween streams a file from one server to another through this
// machine, written to a temporary name and renamed once complete.
func copyBetween(from *model.Server, source string, to *model.Server, destination string) error {
	read := remote.Command(from, "read_as_root", source)
	write := remote.Command(to, "write_copy", path.Dir(destination), destination)

	pipeReader, pipeWriter := io.Pipe()
	read.Stdout, write.Stdin = pipeWriter, pipeReader
	var readStderr, writeStderr bytes.Buffer
	read.Stderr, write.Stderr = &readStderr, &writeStderr
	if err := write.Start(); err != nil {
		return err
	}

	if err := read.Run(); err != nil {
		pipeWriter.CloseWithError(err)
		write.Wait()
		return fmt.Errorf("reading %s on %s: %w: %s", source, from.Name, err, strings.TrimSpace(readStderr.String()))
	}

	pipeWriter.Close()
	if err := write.Wait(); err != nil {
		return fmt.Errorf("writing %s on %s: %w: %s", destination, to.Name, err, strings.TrimSpace(writeStderr.String()))
	}

	return nil
}
