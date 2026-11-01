// Package evaluate judges a processed run: labels from the oracle, an
// independent recomputation of every JA4, and the integrity of what was
// recorded. The queries are the .sql files in this directory, run by DuckDB
// inside the run directory.
package evaluate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv"
	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

const knownReferenceDefect = "reference defect: signature_algorithms_cert"

type machine struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
}

// Label writes derived/labelled.parquet and derived/unlabelled.parquet.
func Label(r run.Run, out io.Writer) error {
	if err := r.RequireDerived(); err != nil {
		return err
	}
	machines, err := labMachines(r)
	if err != nil {
		return err
	}
	var lines []string
	for _, m := range machines {
		line, err := json.Marshal(map[string]string{"host": m.Name, "ip": m.IP})
		if err != nil {
			return err
		}
		lines = append(lines, string(line))
	}
	if err := os.WriteFile(r.Path("derived", "machines.json"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return sql(r, "label.sql", out)
}

// Verify recomputes every JA4 with FoxIO's Python reference on top of tshark,
// which shares no code with the Zeek plugin. It fails on any disagreement
// other than the known reference defect.
func Verify(r run.Run, out io.Writer) error {
	if err := r.RequireDerived(); err != nil {
		return err
	}
	if err := docker.Build(docker.VerifyImage, io.Discard); err != nil {
		return err
	}
	if err := os.MkdirAll(r.Path("derived", "reference"), 0o755); err != nil {
		return err
	}
	derived, err := filepath.Glob(r.Path("derived", "ssl", "*.json"))
	if err != nil {
		return err
	}
	for _, d := range derived {
		name := strings.TrimSuffix(filepath.Base(d), ".json")
		target := r.Path("derived", "reference", name+".json")
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := reference(r, name, target); err != nil {
			return err
		}
	}
	if err := sql(r, "verify.sql", out); err != nil {
		return err
	}
	bad, err := count(r, fmt.Sprintf("SELECT count(*) FROM 'derived/ja4_verify.parquet' WHERE verdict NOT IN ('match', '%s')", knownReferenceDefect))
	if err != nil {
		return err
	}
	if bad > 0 {
		return fmt.Errorf("%d handshakes disagree, see derived/ja4_verify.parquet", bad)
	}
	return nil
}

// Check fails if a checksum does not match, an expected host produced no JA4
// on a day of the run, or the capture has a gap of more than an hour. A
// running sensor can still yield nothing usable (D54), so this counts JA4 per
// host. Expected hosts default to the machines listed in meta.json.
func Check(r run.Run, expected []string, out io.Writer) error {
	if err := r.RequireDerived(); err != nil {
		return err
	}
	bad, err := r.Verify()
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("checksum mismatch: %s", strings.Join(bad, ", "))
	}
	if len(expected) == 0 {
		machines, err := labMachines(r)
		if err != nil {
			return fmt.Errorf("no expected hosts given and none in meta.json: %w", err)
		}
		for _, m := range machines {
			expected = append(expected, m.IP)
		}
	}
	var lines []string
	for _, ip := range expected {
		lines = append(lines, fmt.Sprintf(`{"ip": %q}`, ip))
	}
	if err := os.WriteFile(r.Path("derived", "expected.json"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := sql(r, "integrity.sql", out); err != nil {
		return err
	}
	failures, err := count(r, "SELECT (SELECT count(*) FROM 'derived/per_host_day.parquet' WHERE ja4_records = 0) + (SELECT count(*) FROM 'derived/gaps.parquet')")
	if err != nil {
		return err
	}
	if failures > 0 {
		return fmt.Errorf("%d host-days without JA4 or gaps over an hour", failures)
	}
	fmt.Fprintln(out, "OK")
	return nil
}

func reference(r run.Run, name, out string) error {
	pcap := r.Path("raw", name+".pcap")
	if _, err := os.Stat(pcap); err != nil {
		pcap = r.Path("raw", "pcap", name+".pcap")
	}
	output, err := sh.Out("", nil, "docker", "run", "--rm", "-v", pcap+":/in.pcap:ro", docker.VerifyImage, "/in.pcap", "-J", "--ja4")
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	dec := json.NewDecoder(strings.NewReader(output))
	for {
		var stream map[string]any
		if err := dec.Decode(&stream); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("reference output for %s: %w", name, err)
		}
		ja4, ok := stream["JA4.1"]
		if !ok {
			continue
		}
		srcport, err := strconv.Atoi(fmt.Sprint(stream["srcport"]))
		if err != nil {
			return err
		}
		dstport, err := strconv.Atoi(fmt.Sprint(stream["dstport"]))
		if err != nil {
			return err
		}
		line, err := json.Marshal(map[string]any{
			"filename": name, "src": stream["src"], "srcport": srcport,
			"dst": stream["dst"], "dstport": dstport, "ja4": ja4, "ja4_r": stream["JA4_r.1"],
		})
		if err != nil {
			return err
		}
		buf.Write(append(line, '\n'))
	}
	if err := os.WriteFile(out+".tmp", buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(out+".tmp", out)
}

func labMachines(r run.Run) ([]machine, error) {
	var meta struct {
		Machines []machine `json:"machines"`
	}
	if err := r.ReadMeta(&meta); err != nil {
		return nil, err
	}
	if len(meta.Machines) == 0 {
		return nil, errors.New("meta.json lists no machines: labels need oracle records and machine addresses, which only lab runs have")
	}
	return meta.Machines, nil
}

func sql(r run.Run, file string, w io.Writer) error {
	script, err := tlsinv.Files.ReadFile("evaluate/" + file)
	if err != nil {
		return err
	}
	result, err := sh.Out(r.Dir, bytes.NewReader(script), "duckdb")
	fmt.Fprint(w, result)
	return err
}

func count(r run.Run, query string) (int, error) {
	out, err := sh.Line(r.Dir, "duckdb", "-noheader", "-list", "-c", query)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}
