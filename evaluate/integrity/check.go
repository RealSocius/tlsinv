// Package integrity counts JA4 per expected host and day of a run.
package integrity

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/RealSocius/tlsinv/evaluate/labels"
	"github.com/RealSocius/tlsinv/evaluate/sqlscript"
	"github.com/RealSocius/tlsinv/run"
)

var (
	//go:embed integrity.sql
	integrityQuery []byte

	//go:embed failure_count.sql
	failureCountQuery string
)

// Check judges the integrity of a run by counting JA4 per host.
func Check(recording run.Run, expected []string, report io.Writer) error {
	if err := recording.RequireDerived(); err != nil {
		return err
	}

	mismatched, err := recording.Verify()
	if err != nil {
		return err
	}

	if len(mismatched) > 0 {
		return fmt.Errorf("checksum mismatch: %s", strings.Join(mismatched, ", "))
	}

	if len(expected) == 0 {
		expected, err = machineAddresses(recording)
		if err != nil {
			return err
		}
	}

	if err := writeExpected(recording, expected); err != nil {
		return err
	}

	if err := sqlscript.Run(recording, integrityQuery, report); err != nil {
		return err
	}

	failures, err := sqlscript.Count(recording, failureCountQuery)
	if err != nil {
		return err
	}

	if failures > 0 {
		return fmt.Errorf("%d host-days without JA4 or gaps over an hour", failures)
	}

	fmt.Fprintln(report, "OK")

	return nil
}

// machineAddresses are the addresses of the run's labelled machines.
func machineAddresses(recording run.Run) ([]string, error) {
	machines, err := labels.Machines(recording, os.Stderr)
	if err != nil {
		return nil, fmt.Errorf("no expected hosts given and none in "+run.MetaFile+": %w", err)
	}

	addresses := make([]string, 0, len(machines))
	for _, host := range machines {
		addresses = append(addresses, host.IP)
	}

	return addresses, nil
}

// writeExpected writes derived/expected.json, one address per line, for
// integrity.sql.
func writeExpected(recording run.Run, expected []string) error {
	expectedLines := make([]string, 0, len(expected))
	for _, ip := range expected {
		expectedLines = append(expectedLines, fmt.Sprintf(`{"ip": %q}`, ip))
	}

	return sqlscript.WriteJSONLines(recording.Path(run.Derived, "expected.json"), expectedLines)
}
