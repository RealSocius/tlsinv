package verification

import (
	_ "embed"
	"fmt"
	"io"

	"github.com/RealSocius/tlsinv/evaluate/sqlscript"
	"github.com/RealSocius/tlsinv/run"
)

var (
	//go:embed sql/verify.sql
	verifyQuery []byte

	//go:embed sql/tshark.sql
	tsharkQuery []byte

	//go:embed sql/coverage.sql
	coverageQuery []byte

	//go:embed sql/disagreement_count.sql
	disagreementCountQuery string

	//go:embed sql/mismatch_count.sql
	mismatchCountQuery string
)

// verifyFailures runs the comparison queries and returns one message per
// failed check.
func verifyFailures(recording run.Run, report io.Writer) ([]string, error) {
	if err := sqlscript.Run(recording, verifyQuery, report); err != nil {
		return nil, err
	}

	if err := sqlscript.Run(recording, tsharkQuery, report); err != nil {
		return nil, err
	}

	disagreeing, err := sqlscript.Count(recording, disagreementCountQuery)
	if err != nil {
		return nil, err
	}

	var failures []string
	if disagreeing > 0 {
		failures = append(failures, fmt.Sprintf("%d handshakes disagree with the reference, see "+run.JA4Verify, disagreeing))
	}

	records, err := recording.Records()
	if err != nil {
		return nil, err
	}

	if len(records) == 0 {
		return failures, nil
	}

	if err := sqlscript.Run(recording, coverageQuery, report); err != nil {
		return nil, err
	}

	mismatched, err := sqlscript.Count(recording, mismatchCountQuery)
	if err != nil {
		return nil, err
	}

	if mismatched > 0 {
		failures = append(failures, fmt.Sprintf("%d handshakes have another JA4 in the records than in the pcap, see "+run.Coverage, mismatched))
	}

	return failures, nil
}
