package transfer

import (
	"fmt"
	"io"
	"path"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
	"github.com/RealSocius/tlsinv/run"
)

// relay brings a capture host's sealed files to the server that processes
// them; raw data thus stays on company hosts.
//
// Steps:
//   - Seal what the capture host has finished.
//   - Copy whatever the processing server lacks through this machine,
//     without storing it.
//   - Have the processing server verify every copy against the checksums
//     written on the capture host.
func relay(capture, processing *model.Server, progress io.Writer) error {
	fmt.Fprintln(progress, "sealing completed pcaps on", capture.Name)
	if printed, err := remote.Call(capture, "seal_completed"); err != nil {
		return fmt.Errorf("sealing on %s: %w %s", capture.Name, err, printed)
	}

	sources, err := sealedFiles(capture)
	if err != nil {
		return err
	}

	present, err := presentOn(processing)
	if err != nil {
		return err
	}

	copied := 0
	for runID, sealed := range sources {
		copiedOfRun, err := relayRun(capture, processing, runID, sealed, present)
		if err != nil {
			return err
		}

		copied += copiedOfRun
	}

	fmt.Fprintf(progress, "copied %d files from %s to %s, all checksums match\n", copied, capture.Name, processing.Name)

	return nil
}

// relayRun copies one run's missing files, then verifies the copies, and
// returns how many files it copied.
func relayRun(capture, processing *model.Server, runID string, sealed *runFiles, present map[string]bool) (int, error) {
	destination := path.Join(processing.Runs, runID)

	// meta.json and SHA256SUMS change while a run records, the marker
	// says whether it still does; they are copied every time.
	for _, file := range []string{run.MetaFile, run.Checksums} {
		if err := relayFile(capture, processing, runID, file); err != nil {
			return 0, err
		}
	}

	markerFunction := "unmark_recording"
	if sealed.recording {
		markerFunction = "mark_recording"
	}

	if _, err := remote.Call(processing, markerFunction, path.Join(destination, run.RecordingMarker)); err != nil {
		return 0, err
	}

	copied := 0
	for _, file := range sealed.files {
		if file == run.MetaFile || present[runID+"/"+file] {
			continue
		}

		if err := relayFile(capture, processing, runID, file); err != nil {
			return copied, err
		}

		copied++
	}

	if printed, err := remote.Call(processing, "verify_checksums", destination); err != nil {
		return copied, fmt.Errorf("copies of %s on %s do not match their checksums: %w %s", runID, processing.Name, err, printed)
	}

	return copied, nil
}

// relayFile copies one file of a run from the capture host to the same place
// under the processing server's runs.
func relayFile(capture, processing *model.Server, runID, file string) error {
	return copyBetween(capture, path.Join(capture.Runs, runID, file), processing, path.Join(processing.Runs, runID, file))
}
