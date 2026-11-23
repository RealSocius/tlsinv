// Package evaluate judges a processed run. See README.md.
//
// Commands:
//   - Label: oracle labels for every handshake of a known host.
//   - Verify: every JA4 recomputed by implementations independent of Zeek.
//   - Check: integrity of what was recorded.
//
// The queries are the .sql files of each subpackage, run by DuckDB inside the run directory.
package evaluate

import (
	"io"

	"github.com/RealSocius/tlsinv/evaluate/integrity"
	"github.com/RealSocius/tlsinv/evaluate/labels"
	"github.com/RealSocius/tlsinv/evaluate/verification"
	"github.com/RealSocius/tlsinv/run"
)

// VerifyDockerfile builds the image of the reference implementations.
var VerifyDockerfile = verification.Dockerfile

// Label writes derived/labelled.parquet and derived/unlabelled.parquet.
func Label(recording run.Run, report io.Writer) error {
	return labels.Label(recording, report)
}

// Verify recomputes every JA4 with FoxIO's Python reference on top of tshark,
// which shares no code with the Zeek plugin.
//
// Fails on:
//   - any disagreement other than the known reference defect.
//   - with the sensor's records: one handshake with two JA4s. Comparing the
//     records with the pcaps of the same time also measures live capture loss.
func Verify(recording run.Run, report io.Writer) error {
	return verification.Verify(recording, report)
}

// Check counts JA4 per host, because a running sensor can still yield nothing usable.
//
// Fails on:
//   - a checksum that does not match.
//   - an expected host with no JA4 on a day of the run.
//   - a capture gap of more than an hour.
//
// Expected hosts default to the machines listed in meta.json.
func Check(recording run.Run, expected []string, report io.Writer) error {
	return integrity.Check(recording, expected, report)
}
