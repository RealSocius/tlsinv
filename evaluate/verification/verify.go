// Package verification recomputes every JA4 with implementations independent of Zeek and compares them.
package verification

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/run"
)

// Verify recomputes every JA4 with FoxIO's reference and tshark's dissector and compares them with Zeek's.
func Verify(recording run.Run, report io.Writer) error {
	if err := verifyPrerequisites(recording); err != nil {
		return err
	}

	if err := os.MkdirAll(recording.Path(run.Derived, "reference"), 0o755); err != nil {
		return err
	}

	pcaps, err := recording.Pcaps()
	if err != nil {
		return err
	}

	if err := recomputeMissing(recording, pcaps, foxioReference, report); err != nil {
		return err
	}

	if err := os.MkdirAll(recording.Path(run.Derived, "tshark"), 0o755); err != nil {
		return err
	}

	if err := recomputeMissing(recording, pcaps, tsharkDissector, report); err != nil {
		return err
	}

	failures, err := verifyFailures(recording, report)
	if err != nil {
		return err
	}

	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}

	return nil
}

// verifyPrerequisites fails when the run has no tables to compare yet; it builds the verify image if needed.
func verifyPrerequisites(recording run.Run) error {
	if err := recording.RequireDerived(); err != nil {
		return err
	}

	if _, err := os.Stat(recording.Path(run.PcapSSL)); err != nil {
		return fmt.Errorf("%s: no processed pcaps yet, nothing to recompute", recording.Directory)
	}

	return docker.EnsureImage(docker.VerifyImage, Dockerfile)
}

// unverifiedPcaps is the processed pcaps that have no
// derived/<directory>/<name><extension> yet.
func unverifiedPcaps(recording run.Run, pcaps []string, directory, extension string) []string {
	var pending []string
	for _, pcap := range pcaps {
		name := run.DerivedName(pcap)
		if _, err := os.Stat(recording.Path(run.PcapSSLDirectory, name+".json")); err != nil {
			continue
		}

		if _, err := os.Stat(recording.Path(run.Derived, directory, name+extension)); err != nil {
			pending = append(pending, pcap)
		}
	}

	return pending
}
