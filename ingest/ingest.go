// Package ingest turns a run's raw pcaps into derived/ssl.parquet with Zeek
// and the JA4 plugin. raw/ is never written except to seal it; derived/ can be
// deleted and rebuilt at any time.
package ingest

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

type provenance struct {
	Image    string   `json:"image"`
	Versions []string `json:"versions"`
}

func Process(r run.Run, out io.Writer) error {
	pcaps, err := r.Pcaps()
	if err != nil {
		return err
	}
	if len(pcaps) == 0 {
		return fmt.Errorf("%s: no pcaps", r.Dir)
	}
	if r.Recording() {
		pcaps = completed(pcaps)
	}
	if err := r.Seal(pcaps...); err != nil {
		return err
	}
	if err := os.MkdirAll(r.Path("derived", "ssl"), 0o755); err != nil {
		return err
	}
	if err := checkProvenance(r); err != nil {
		return err
	}
	for _, pcap := range pcaps {
		target := r.Path("derived", "ssl", run.DerivedName(pcap)+".json")
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := zeek(r.Dir, pcap, target, out); err != nil {
			return err
		}
	}
	// filename keeps the source pcap next to every record: a lab pcap is named
	// after its machine, a site pcap after its hour.
	_, err = sh.Out(r.Dir, nil, "duckdb", "-c", `COPY (SELECT * REPLACE (regexp_extract(filename, '([^/]+)\.json$', 1) AS filename)
		FROM read_json_auto('derived/ssl/*.json', filename = true, union_by_name = true))
		TO 'derived/ssl.parquet' (FORMAT parquet)`)
	if err != nil {
		return err
	}
	count, err := sh.Line(r.Dir, "duckdb", "-noheader", "-list", "-c", "SELECT count(*) FROM 'derived/ssl.parquet'")
	fmt.Fprintf(out, "%s: %s records\n", r.Path("derived", "ssl.parquet"), count)
	return err
}

// Every derived file must come from the same Zeek and plugin build, or a JA4
// difference between two hours could be an artefact of reprocessing.
func checkProvenance(r run.Run) error {
	image, err := docker.ImageID(docker.SensorImage)
	if err != nil {
		return fmt.Errorf("sensor image missing, run 'tlsinv build': %w", err)
	}
	versions, err := sh.Out("", nil, "docker", "run", "--rm", docker.SensorImage, "sh", "-c", "zeek --version; zkg list")
	if err != nil {
		return err
	}
	current := provenance{Image: image, Versions: strings.Split(strings.TrimSpace(versions), "\n")}
	path := r.Path("derived", "provenance.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		data, err := json.MarshalIndent(current, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, append(data, '\n'), 0o644)
	}
	if err != nil {
		return err
	}
	var recorded provenance
	if err := json.Unmarshal(data, &recorded); err != nil {
		return err
	}
	if !reflect.DeepEqual(recorded, current) {
		return fmt.Errorf("%s/derived was built by another sensor image; delete derived/ to rebuild", r.Dir)
	}
	return nil
}

// zeek writes ssl.log of one pcap (relative to the run directory dir) as JSON
// lines to out, and remarks about the file to out with .log in place of .json.
//
// A sensor that dies mid-write leaves a partial last packet. Zeek stops there
// with exit 1 and drops every connection still open at that point. tcpdump -r
// copies every complete packet and stops there; the raw file stays untouched
// and the truncation is reported.
//
// -C: virtual NICs offload checksum computation, so Zeek would drop every
// packet as corrupt and silently produce no ssl.log at all.
func zeek(dir, pcap, out string, progress io.Writer) error {
	work, err := os.MkdirTemp("", "tlsinv-zeek-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	output, err := sh.Out("", nil, "docker", "run", "--rm", "-v", filepath.Join(dir, pcap)+":/in.pcap:ro", "-v", work+":/out", "-w", "/out",
		docker.SensorImage, "sh", "-c", `
			tcpdump -r /in.pcap -w /out/clean.pcap 2>/out/tcpdump.err
			grep -h truncated /out/tcpdump.err
			zeek -C -r /out/clean.pcap local LogAscii::use_json=T >/dev/null`)
	if err != nil {
		return err
	}
	var remarks []string
	if line := strings.TrimSpace(output); line != "" {
		remarks = append(remarks, pcap+": "+line)
	}
	ssl, sslErr := os.ReadFile(filepath.Join(work, "ssl.log"))
	if os.IsNotExist(sslErr) {
		// Connections without a TLS handshake are legitimate in a single file;
		// across a whole run they are the checksum failure, which 'tlsinv integrity'
		// catches per host.
		if _, err := os.Stat(filepath.Join(work, "conn.log")); err == nil {
			remarks = append(remarks, pcap+": connections but no TLS handshake")
		}
	} else if sslErr != nil {
		return sslErr
	}
	logPath := strings.TrimSuffix(out, ".json") + ".log"
	if err := os.WriteFile(logPath, []byte(strings.Join(remarks, "\n")), 0o644); err != nil {
		return err
	}
	for _, remark := range remarks {
		fmt.Fprintln(progress, remark)
	}
	if err := os.WriteFile(out+".tmp", ssl, 0o644); err != nil {
		return err
	}
	return os.Rename(out+".tmp", out)
}

// completed drops the newest pcap of each sensor directory: while a run is
// recording, that one is still being written.
func completed(pcaps []string) []string {
	newest := map[string]string{}
	for _, p := range pcaps {
		if dir := filepath.Dir(p); p > newest[dir] {
			newest[dir] = p
		}
	}
	var done []string
	for _, p := range pcaps {
		if newest[filepath.Dir(p)] != p {
			done = append(done, p)
		}
	}
	return done
}
