// Package transfer moves run files between servers and into the local cache,
// also after a pipeline step ran on the server.
package transfer

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
	"github.com/RealSocius/tlsinv/run"
)

func Sync(config *model.Config, server *model.Server, progress io.Writer) error {
	if err := model.RequireSSH(server, "sync"); err != nil {
		return err
	}

	processing, err := model.ProcessingServer(config, server)
	if err != nil {
		return err
	}

	if processing != server {
		if err := relay(server, processing, progress); err != nil {
			return err
		}
	}

	fmt.Fprintln(progress, "processing on", processing.Name)
	if err := processRemote(processing); err != nil {
		return err
	}

	cache := server.CacheDirectory()
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}

	if err := removeRecordingMarkers(cache); err != nil {
		return err
	}

	files, err := copyCached(processing, cache)
	if err != nil {
		return err
	}

	if err := writePcapCounts(processing, cache); err != nil {
		return err
	}

	fmt.Fprintf(progress, "synced %d files into %s\n", files, cache)

	return nil
}

// processRemote processes every run on processing; any failure is reported,
// not swallowed.
func processRemote(processing *model.Server) error {
	if failures, err := remote.Call(processing, "process_all"); err != nil {
		return fmt.Errorf("processing on %s failed: %s", processing.Name, strings.TrimSpace(failures))
	}

	return nil
}

// A run that stopped recording on the server must stop here too; the copy
// brings the marker back to every run still recording.
func removeRecordingMarkers(cache string) error {
	markers, err := filepath.Glob(filepath.Join(cache, "*", run.RecordingMarker))
	if err != nil {
		return err
	}

	for _, marker := range markers {
		if err := os.Remove(marker); err != nil {
			return err
		}
	}

	return nil
}
