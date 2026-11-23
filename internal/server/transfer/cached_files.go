package transfer

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
	"github.com/RealSocius/tlsinv/run"
)

// cachedFiles is what a sync copies from each run: enough to evaluate and show
// it, nothing raw.
var cachedFiles = []string{
	run.MetaFile,
	run.RecordingMarker,
	run.SSL,
	run.Labelled,
	run.JA4Verify,
	run.Coverage,
	run.CaptureLoss,
	run.PerHostDay,
	run.Gaps,
	run.Provenance,
}

// cacheReceiver writes the stream of send_cached into the cache and counts
// the files.
type cacheReceiver struct {
	processing *model.Server
	cache      string
	files      int
}

// copyCached receives the stream of send_cached into cache and returns how
// many files it wrote.
func copyCached(processing *model.Server, cache string) (int, error) {
	receiver := &cacheReceiver{processing: processing, cache: cache}
	err := remote.Stream(processing, receiver.receiveAll, "send_cached", cachedFiles...)

	return receiver.files, err
}

// receiveAll reads "<size> <path>" headers, each followed by the file, until
// the stream ends.
func (receiver *cacheReceiver) receiveAll(stdout io.Reader) error {
	buffered := bufio.NewReader(stdout)
	for {
		header, err := buffered.ReadString('\n')
		if errors.Is(err, io.EOF) && header == "" {
			return nil
		}

		if err != nil {
			return err
		}

		if err := receiver.receiveFile(header, buffered); err != nil {
			return err
		}

		receiver.files++
	}
}

// receiveFile writes one file of the stream, named by header, into the cache.
func (receiver *cacheReceiver) receiveFile(header string, buffered *bufio.Reader) error {
	sizeText, name, ok := strings.Cut(strings.TrimSpace(header), " ")
	size, convertErr := strconv.ParseInt(sizeText, 10, 64)
	if !ok || convertErr != nil {
		return fmt.Errorf("sync from %s: bad header %q", receiver.processing.Name, header)
	}

	target := filepath.Join(receiver.cache, filepath.Clean(name))
	if !strings.HasPrefix(target, receiver.cache+string(filepath.Separator)) {
		return fmt.Errorf("refusing %s from %s: outside the cache", name, receiver.processing.Name)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	file, err := os.Create(target + ".tmp")
	if err != nil {
		return err
	}

	if _, err := io.CopyN(file, buffered, size); err != nil {
		file.Close()
		return fmt.Errorf("sync from %s: %s: %w", receiver.processing.Name, name, err)
	}

	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(target+".tmp", target)
}
