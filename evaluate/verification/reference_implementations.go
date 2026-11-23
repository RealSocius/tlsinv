package verification

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/run"
)

// Dockerfile builds the image of the reference implementations.
//
//go:embed Dockerfile
var Dockerfile []byte

var (
	//go:embed scripts/reference_pcap.sh
	referenceScript string

	//go:embed scripts/tshark_pcap.sh
	dissectorScript string
)

var (
	foxioReference = referenceImplementation{
		directory:  "reference",
		extension:  ".json",
		progress:   "reference JA4 over %d pcaps …\n",
		workPrefix: "tlsinv-reference-",
		script:     referenceScript,
		keep:       keepReference,
	}

	// tsharkDissector is the JA4 that Wireshark's TLS dissector computes itself (tls.handshake.ja4).
	//
	// Why:
	//   - a third implementation, besides the plugin and FoxIO's script, for where those two disagree.
	//   - tshark stops with an error at a partial last packet but has written what came before,
	//     so its exit code is no failure; a missing handshake shows as "zeek only" in ja4_tshark.parquet.
	tsharkDissector = referenceImplementation{
		directory:  "tshark",
		extension:  ".csv",
		progress:   "tshark's own JA4 over %d pcaps …\n",
		workPrefix: "tlsinv-tshark-",
		script:     dissectorScript,
		keep:       keepDissector,
	}
)

// referenceImplementation is one JA4 implementation that Verify runs over pcaps in the verify image.
//
// Fields:
//   - directory, extension: its result per pcap is derived/<directory>/<name><extension>.
//   - progress: the format of the line printed before it runs, given the pcap count.
//   - workPrefix: the prefix of its temporary work directory.
//   - script: its per-pcap script for docker.EachPcap.
//   - keep: moves one pcap's result from the work directory to target.
type referenceImplementation struct {
	directory  string
	extension  string
	progress   string
	workPrefix string
	script     string
	keep       func(work, pcap, name, target string) error
}

// referenceBatch is the pcaps one implementation runs over in one container.
type referenceBatch struct {
	recording      run.Run
	pcaps          []string
	implementation referenceImplementation
}

// recomputeMissing runs implementation, in parallel in one container, over the pcaps it has no result for yet.
func recomputeMissing(recording run.Run, pcaps []string, implementation referenceImplementation, report io.Writer) error {
	pending := unverifiedPcaps(recording, pcaps, implementation.directory, implementation.extension)
	if len(pending) == 0 {
		return nil
	}

	fmt.Fprintf(report, implementation.progress, len(pending))
	batch := referenceBatch{recording: recording, pcaps: pending, implementation: implementation}

	return docker.EachPcap(
		docker.VerifyImage,
		recording.Directory,
		implementation.workPrefix,
		pending,
		run.DerivedName,
		implementation.script,
		batch.keepAll,
	)
}

// keepAll moves every pcap's result out of work, in pcap order.
func (batch referenceBatch) keepAll(work string) error {
	for _, pcap := range batch.pcaps {
		name := run.DerivedName(pcap)
		target := batch.recording.Path(run.Derived, batch.implementation.directory, name+batch.implementation.extension)
		if err := batch.implementation.keep(work, pcap, name, target); err != nil {
			return err
		}
	}

	return nil
}

// keepReference checks the reference's exit code for one pcap and writes its JA4 to target.
func keepReference(work, pcap, name, target string) error {
	if err := docker.CheckExit(workFile(work, name, ".exit"), workFile(work, name, ".err"), pcap, "reference"); err != nil {
		return err
	}

	referenceOutput, err := os.ReadFile(workFile(work, name, ".json"))
	if err != nil {
		return err
	}

	return writeReference(string(referenceOutput), name, target)
}

// keepDissector copies tshark's CSV for one pcap to target.
func keepDissector(work, pcap, name, target string) error {
	dissectorCSV, err := os.ReadFile(workFile(work, name, ".csv"))
	if err != nil {
		return fmt.Errorf("%s: tshark did not run: %w", pcap, err)
	}

	return os.WriteFile(target, dissectorCSV, 0o644)
}

// workFile is the file a per-pcap script wrote into work for name.
func workFile(work, name, extension string) string {
	return filepath.Join(work, name+extension)
}
