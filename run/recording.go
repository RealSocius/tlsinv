package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// RecordingMarker exists while sensors record; the newest pcap of each sensor
// is then still being written and must not be processed or sealed.
const RecordingMarker = "RECORDING"

// Open starts a run that sensors record into and Seal closes.
//
// Steps:
//   - Read the recorder's description from metaPath.
//   - Add the run id, the profile, the start and the tlsinv build.
//   - Write meta.json and mark the run as recording.
func Open(profile, metaPath string) (Run, error) {
	meta := map[string]any{}
	recorderMeta, err := os.ReadFile(metaPath)
	if err != nil {
		return Run{}, err
	}

	if err := json.Unmarshal(recorderMeta, &meta); err != nil {
		return Run{}, fmt.Errorf("%s: %w", metaPath, err)
	}

	run, header, err := Create(profile)
	if err != nil {
		return run, err
	}

	if err := mergeHeader(meta, header); err != nil {
		return run, err
	}

	if err := run.WriteMeta(meta); err != nil {
		return run, err
	}

	return run, run.MarkRecording()
}

// mergeHeader sets header's fields in meta under their JSON names.
func mergeHeader(meta map[string]any, header Header) error {
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return err
	}

	return json.Unmarshal(headerJSON, &meta)
}

// MarkRecording creates the RecordingMarker.
func (run Run) MarkRecording() error { return os.WriteFile(run.Path(RecordingMarker), nil, 0o644) }

// EndRecording removes the RecordingMarker; a missing one is no error.
func (run Run) EndRecording() error {
	err := os.Remove(run.Path(RecordingMarker))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

// Recording reports whether the RecordingMarker exists.
func (run Run) Recording() bool {
	_, err := os.Stat(run.Path(RecordingMarker))

	return err == nil
}

// SealCompleted seals the pcaps a recording run has finished, so they can be
// copied off the capture host with their checksums.
func (run Run) SealCompleted() (int, error) {
	pcaps, err := run.Pcaps()
	if err != nil {
		return 0, err
	}

	if run.Recording() {
		pcaps = Completed(pcaps)
	}

	records, err := run.Records()
	if err != nil {
		return 0, err
	}

	files := slices.Concat(pcaps, records)

	return len(files), run.Seal(files...)
}

// Completed drops the newest pcap of each sensor directory: while a run is
// recording, that one is still being written.
func Completed(pcaps []string) []string {
	newestPerDirectory := map[string]string{}
	for _, pcap := range pcaps {
		if directory := filepath.Dir(pcap); pcap > newestPerDirectory[directory] {
			newestPerDirectory[directory] = pcap
		}
	}

	var completed []string
	for _, pcap := range pcaps {
		if newestPerDirectory[filepath.Dir(pcap)] != pcap {
			completed = append(completed, pcap)
		}
	}

	return completed
}
