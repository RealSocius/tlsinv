// Package ingest turns a run's raw data into tables. See README.md.
//
// Outputs:
//   - derived/ssl.parquet from the sensor's Zeek records; a run without
//     records, recorded before the sensor kept them, takes its handshakes
//     from the pcaps.
//   - derived/pcap_ssl.parquet from Zeek with the JA4 plugin over the pcaps.
//
// raw/ is only ever sealed; derived/ can be deleted and rebuilt at any time.
package ingest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/run"
)

// ErrNothingCompleted is a recording run before its first rotation.
var ErrNothingCompleted = errors.New("nothing completed yet, the first file closes after one rotation")

// Process seals a run's inputs and writes its derived tables.
//
// Steps:
//   - Seal the completed pcaps and every record.
//   - Check that derived/ comes from the current sensor image.
//   - Run Zeek over the pcaps without derived/ssl/<name>.json.
//   - Rewrite every table.
func Process(recording run.Run, progress io.Writer) error {
	if err := keepOpenFileLimit(); err != nil {
		return err
	}

	pcaps, records, err := inputs(recording)
	if err != nil {
		return err
	}

	if err := recording.Seal(slices.Concat(pcaps, records)...); err != nil {
		return err
	}

	if err := os.MkdirAll(recording.Path(run.PcapSSLDirectory), 0o755); err != nil {
		return err
	}

	if err := checkProvenance(recording); err != nil {
		return err
	}

	if pendingPcaps := unprocessedPcaps(recording, pcaps); len(pendingPcaps) > 0 {
		fmt.Fprintf(progress, "zeek over %d pcaps …\n", len(pendingPcaps))
		if err := zeekOverPcaps(recording, pendingPcaps, progress); err != nil {
			return err
		}
	}

	if err := writeTables(recording, pcaps, records); err != nil {
		return err
	}

	handshakeCount, err := duckdb.Scalar(recording.Directory, handshakeCountQuery)
	fmt.Fprintf(progress, "%s: %s handshakes from %d records, %d pcaps\n", recording.Path(run.SSL), handshakeCount, len(records), len(pcaps))

	return err
}

// inputs lists the pcaps and records to process; while recording, the newest
// pcap of each sensor is still being written and is left out.
func inputs(recording run.Run) (pcaps, records []string, err error) {
	if pcaps, err = recording.Pcaps(); err != nil {
		return nil, nil, err
	}

	if records, err = recording.Records(); err != nil {
		return nil, nil, err
	}

	if len(pcaps) == 0 && len(records) == 0 {
		return nil, nil, fmt.Errorf("%s: no pcaps and no records", recording.Directory)
	}

	if recording.Recording() {
		pcaps = run.Completed(pcaps)
	}

	if len(pcaps) == 0 && len(records) == 0 {
		return nil, nil, fmt.Errorf("%s: %w", recording.Directory, ErrNothingCompleted)
	}

	return pcaps, records, nil
}

// unprocessedPcaps are the pcaps without derived/ssl/<name>.json.
func unprocessedPcaps(recording run.Run, pcaps []string) []string {
	var pendingPcaps []string
	for _, pcap := range pcaps {
		if _, err := os.Stat(recording.Path(run.PcapSSLDirectory, run.DerivedName(pcap)+".json")); err != nil {
			pendingPcaps = append(pendingPcaps, pcap)
		}
	}

	return pendingPcaps
}
