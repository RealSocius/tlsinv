// Package ingest turns a run's raw data into tables: the sensor's Zeek
// records into derived/ssl.parquet, and Zeek with the JA4 plugin over the
// pcaps into derived/pcap_ssl.parquet. A run without records, recorded before
// the sensor kept them, takes its handshakes from the pcaps. raw/ is never
// written except to seal it; derived/ can be deleted and rebuilt at any time.
package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"

	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/duck"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

// ErrNothingCompleted is a recording run before its first rotation.
var ErrNothingCompleted = errors.New("nothing completed yet, the first file closes after one rotation")

type provenance struct {
	Image    string   `json:"image"`
	Versions []string `json:"versions"`
}

func Process(r run.Run, out io.Writer) error {
	if err := keepOpenFileLimit(); err != nil {
		return err
	}
	pcaps, records, err := inputs(r)
	if err != nil {
		return err
	}
	if err := r.Seal(append(pcaps, records...)...); err != nil {
		return err
	}
	if err := os.MkdirAll(r.Path(run.PcapSSLDir), 0o755); err != nil {
		return err
	}
	if err := checkProvenance(r); err != nil {
		return err
	}
	if err := zeekPending(r, pcaps, out); err != nil {
		return err
	}
	if err := writeTables(r, pcaps, records); err != nil {
		return err
	}
	count, err := duck.Scalar(r.Dir, "SELECT count(*) FROM '"+run.SSL+"'")
	fmt.Fprintf(out, "%s: %s handshakes from %d records, %d pcaps\n", r.Path(run.SSL), count, len(records), len(pcaps))
	return err
}

func inputs(r run.Run) (pcaps, records []string, err error) {
	if pcaps, err = r.Pcaps(); err != nil {
		return nil, nil, err
	}
	if records, err = r.Records(); err != nil {
		return nil, nil, err
	}
	if len(pcaps) == 0 && len(records) == 0 {
		return nil, nil, fmt.Errorf("%s: no pcaps and no records", r.Dir)
	}
	if r.Recording() {
		pcaps = run.Completed(pcaps)
	}
	if len(pcaps) == 0 && len(records) == 0 {
		return nil, nil, fmt.Errorf("%s: %w", r.Dir, ErrNothingCompleted)
	}
	return pcaps, records, nil
}

func zeekPending(r run.Run, pcaps []string, out io.Writer) error {
	var todo []string
	for _, pcap := range pcaps {
		if _, err := os.Stat(r.Path(run.PcapSSLDir, run.DerivedName(pcap)+".json")); err != nil {
			todo = append(todo, pcap)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	fmt.Fprintf(out, "zeek over %d pcaps …\n", len(todo))
	return zeek(r, todo, out)
}

func writeTables(r run.Run, pcaps, records []string) error {
	if len(pcaps) > 0 {
		// filename keeps the source pcap next to every record: a lab pcap is
		// named after its machine, a site pcap after its hour.
		if err := duck.Exec(r.Dir, `COPY (SELECT * REPLACE (regexp_extract(filename, '([^/]+)\.json$', 1) AS filename, nullif(ja4, '') AS ja4)
			FROM read_json_auto('`+run.PcapSSLDir+`/*.json', filename = true, union_by_name = true))
			TO '`+run.PcapSSL+`' (FORMAT parquet)`); err != nil {
			return err
		}
	}
	streams := map[string]int{}
	for _, record := range records {
		streams[strings.SplitN(filepath.Base(record), ".", 2)[0]]++
	}
	handshakes := `SELECT * FROM '` + run.PcapSSL + `'`
	if len(records) > 0 {
		if streams["ssl"] == 0 {
			return fmt.Errorf("%s: the records hold no TLS handshake yet", r.Dir)
		}
		handshakes = recordsOf("ssl")
	}
	if err := writeSideStreams(r, streams); err != nil {
		return err
	}
	// Zeek writes an ssl record without JA4 when it saw the connection's TLS
	// but not its ClientHello (B30); that is no fingerprint, so it is NULL here
	// like a connection without TLS, not an empty value counted as one.
	return duck.Exec(r.Dir, `COPY (SELECT * REPLACE (nullif(ja4, '') AS ja4) FROM (`+handshakes+`)) TO '`+run.SSL+`' (FORMAT parquet)`)
}

func writeSideStreams(r run.Run, streams map[string]int) error {
	if streams["capture_loss"] > 0 {
		if err := duck.Exec(r.Dir, `COPY (`+recordsOf("capture_loss")+`) TO '`+run.CaptureLoss+`' (FORMAT parquet)`); err != nil {
			return err
		}
	}
	if streams["http"] > 0 {
		return duck.Exec(r.Dir, `COPY (SELECT * REPLACE (nullif(ja4h, '') AS ja4h) FROM (`+recordsOf("http")+`)) TO '`+run.Derived+`/http.parquet' (FORMAT parquet)`)
	}
	return nil
}

// recordsOf reads one stream of the sensor's records; filename keeps the
// record file, such as go-26/ssl.20261105T212500Z, next to every row.
func recordsOf(stream string) string {
	return `SELECT * REPLACE (regexp_extract(filename, '` + run.RecordDir("") + `/(.+)\.log\.gz$', 1) AS filename)
		FROM read_json_auto('` + run.RecordDir("") + `/**/` + stream + `.*.log.gz', filename = true, union_by_name = true)`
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
	path := r.Path(run.Provenance)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return run.WriteJSON(path, current)
	}
	if err != nil {
		return err
	}
	var recorded provenance
	if err := json.Unmarshal(data, &recorded); err != nil {
		return err
	}
	if !reflect.DeepEqual(recorded, current) {
		return fmt.Errorf("%s/"+run.Derived+" was built by another sensor image; delete "+run.Derived+"/ to rebuild", r.Dir)
	}
	return nil
}

// zeek runs Zeek over the given pcaps of a run. Each pcap yields derived/ssl/<name>.json and a .log with remarks.
//
// A sensor that dies mid-write leaves a partial last packet. Zeek stops there
// with exit 1 and drops every connection still open at that point. tcpdump -r
// copies every complete packet and stops there; the raw file stays untouched
// and the truncation is reported.
//
// -C: virtual NICs offload checksum computation, so Zeek would drop every
// packet as corrupt and silently produce no ssl.log at all.
func zeek(r run.Run, pcaps []string, progress io.Writer) error {
	return docker.EachPcap(docker.SensorImage, r.Dir, "tlsinv-zeek-", pcaps, `
			d="/work/$2"; mkdir -p "$d" && cd "$d"
			tcpdump -r "/run/$1" -w clean.pcap 2>tcpdump.err
			zeek -C -r clean.pcap local LogAscii::use_json=T >/dev/null 2>zeek.err; echo $? > exit
			rm -f clean.pcap`, func(work string) error {
		for _, pcap := range pcaps {
			if err := keepZeekOutput(r, pcap, work, progress); err != nil {
				return err
			}
		}
		return nil
	})
}

func keepZeekOutput(r run.Run, pcap, work string, progress io.Writer) error {
	name := run.DerivedName(pcap)
	dir := filepath.Join(work, name)
	code, err := os.ReadFile(filepath.Join(dir, "exit"))
	if err != nil {
		return fmt.Errorf("%s: zeek did not run: %w", pcap, err)
	}
	if strings.TrimSpace(string(code)) != "0" {
		msg, _ := os.ReadFile(filepath.Join(dir, "zeek.err"))
		return fmt.Errorf("%s: zeek exit %s: %s", pcap, strings.TrimSpace(string(code)), strings.TrimSpace(string(msg)))
	}
	var remarks []string
	if trunc, err := os.ReadFile(filepath.Join(dir, "tcpdump.err")); err == nil {
		for _, line := range strings.Split(string(trunc), "\n") {
			if strings.Contains(line, "truncated") {
				remarks = append(remarks, pcap+": "+strings.TrimSpace(line))
			}
		}
	}
	ssl, sslErr := os.ReadFile(filepath.Join(dir, "ssl.log"))
	if os.IsNotExist(sslErr) {
		// Connections without a TLS handshake are legitimate in a single
		// file; across a whole run they are the checksum failure, which
		// 'tlsinv integrity' catches per host.
		if _, err := os.Stat(filepath.Join(dir, "conn.log")); err == nil {
			remarks = append(remarks, pcap+": connections but no TLS handshake")
		}
	} else if sslErr != nil {
		return sslErr
	}
	target := r.Path(run.PcapSSLDir, name+".json")
	if err := os.WriteFile(strings.TrimSuffix(target, ".json")+".log", []byte(strings.Join(remarks, "\n")), 0o644); err != nil {
		return err
	}
	for _, remark := range remarks {
		fmt.Fprintln(progress, remark)
	}
	if err := os.WriteFile(target+".tmp", ssl, 0o644); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}

// keepOpenFileLimit passes Go's raised open-file limit on to duckdb: Go
// restores the original soft limit (often 1024) for child processes unless the
// program set the limit itself, and a long site run has thousands of record
// files that duckdb opens at once.
func keepOpenFileLimit() error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return err
	}
	return syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
}
