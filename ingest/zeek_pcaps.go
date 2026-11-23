package ingest

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed zeek_pcap.sh
var zeekPcapScript string

// zeekBatch is the pcaps Zeek runs over in one container.
type zeekBatch struct {
	recording run.Run
	pcaps     []string
	progress  io.Writer
}

// zeekOverPcaps runs Zeek over the given pcaps of a run in the sensor image.
//
// Writes per pcap:
//   - derived/ssl/<name>.json: Zeek's ssl.log.
//   - derived/ssl/<name>.log: remarks, also printed to progress.
func zeekOverPcaps(recording run.Run, pcaps []string, progress io.Writer) error {
	batch := zeekBatch{recording: recording, pcaps: pcaps, progress: progress}

	return docker.EachPcap(
		docker.SensorImage,
		recording.Directory,
		"tlsinv-zeek-",
		pcaps,
		run.DerivedName,
		zeekPcapScript,
		batch.keepAll,
	)
}

// keepAll moves every pcap's Zeek output out of work, in pcap order.
func (batch zeekBatch) keepAll(work string) error {
	for _, pcap := range batch.pcaps {
		if err := keepZeekOutput(batch.recording, pcap, work, batch.progress); err != nil {
			return err
		}
	}

	return nil
}

// keepZeekOutput moves one pcap's Zeek output from work into derived/ssl/.
func keepZeekOutput(recording run.Run, pcap, work string, progress io.Writer) error {
	name := run.DerivedName(pcap)
	pcapWork := filepath.Join(work, name)
	if err := docker.CheckExit(filepath.Join(pcapWork, "exit"), filepath.Join(pcapWork, "zeek.err"), pcap, "zeek"); err != nil {
		return err
	}

	sslLog, handshakeRemark, err := readSSLLog(pcap, pcapWork)
	if err != nil {
		return err
	}

	remarks := truncationRemarks(pcap, pcapWork)
	if handshakeRemark != "" {
		remarks = append(remarks, handshakeRemark)
	}

	remarksPath := recording.Path(run.PcapSSLDirectory, name+".log")
	if err := os.WriteFile(remarksPath, []byte(strings.Join(remarks, "\n")), 0o644); err != nil {
		return err
	}

	for _, remark := range remarks {
		fmt.Fprintln(progress, remark)
	}

	return run.WriteFileAtomic(recording.Path(run.PcapSSLDirectory, name+".json"), sslLog)
}

// readSSLLog reads Zeek's ssl.log for pcap; a missing one is no error, but a
// remark when Zeek saw connections.
func readSSLLog(pcap, pcapWork string) ([]byte, string, error) {
	sslLog, err := os.ReadFile(filepath.Join(pcapWork, "ssl.log"))
	if !os.IsNotExist(err) {
		return sslLog, "", err
	}

	// Connections without a TLS handshake are legitimate in one file; across
	// a whole run 'tlsinv integrity' catches them per host.
	if _, err := os.Stat(filepath.Join(pcapWork, "conn.log")); err != nil {
		return nil, "", nil
	}

	return nil, pcap + ": connections but no TLS handshake", nil
}

// truncationRemarks are the lines of tcpdump.err that report a partial last
// packet, each prefixed with the pcap.
func truncationRemarks(pcap, pcapWork string) []string {
	tcpdumpErrors, err := os.ReadFile(filepath.Join(pcapWork, "tcpdump.err"))
	if err != nil {
		return nil
	}

	var remarks []string
	for _, message := range strings.Split(string(tcpdumpErrors), "\n") {
		if strings.Contains(message, "truncated") {
			remarks = append(remarks, pcap+": "+strings.TrimSpace(message))
		}
	}

	return remarks
}
