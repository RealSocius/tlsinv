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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv"
	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

const knownReferenceDefect = "reference defect: signature_algorithms_cert"

// A machine of a lab run holds its address for the whole run; a container
// holds it from the map that shows it until the next one, so From and To are
// set only for containers (Unix seconds, unset at the run's ends).
type machine struct {
	Name string   `json:"name"`
	IP   string   `json:"ip"`
	From *float64 `json:"valid_from,omitempty"`
	To   *float64 `json:"valid_to,omitempty"`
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
	oracles, err := filepath.Glob(r.Path("raw", "*.oracle.json"))
	if err != nil {
		return err
	}
	if len(oracles) == 0 {
		if r.Recording() {
			return errors.New("the run is still recording: the oracle's records are collected when it stops (lab.sh stop); label after that")
		}
		return errors.New("this run has no oracle records (raw/*.oracle.json), so there is nothing to label from")
	}
	var lines []string
	for _, m := range machines {
		line, err := json.Marshal(map[string]any{"host": m.Name, "ip": m.IP, "valid_from": m.From, "valid_to": m.To})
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
// other than the known reference defect. With the sensor's records it also
// compares them with the pcaps of the same time, which measures live capture
// loss and fails if one handshake has two JA4s.
func Verify(r run.Run, out io.Writer) error {
	if err := r.RequireDerived(); err != nil {
		return err
	}
	if _, err := os.Stat(r.Path("derived", "pcap_ssl.parquet")); err != nil {
		return fmt.Errorf("%s: no processed pcaps yet, nothing to recompute", r.Dir)
	}
	if _, err := docker.ImageID(docker.VerifyImage); err != nil {
		if err := docker.Build(docker.VerifyImage, io.Discard); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(r.Path("derived", "reference"), 0o755); err != nil {
		return err
	}
	pcaps, err := r.Pcaps()
	if err != nil {
		return err
	}
	var todo []string
	for _, pcap := range pcaps {
		name := run.DerivedName(pcap)
		if _, err := os.Stat(r.Path("derived", "ssl", name+".json")); err != nil {
			continue
		}
		if _, err := os.Stat(r.Path("derived", "reference", name+".json")); err != nil {
			todo = append(todo, pcap)
		}
	}
	if len(todo) > 0 {
		fmt.Fprintf(out, "reference JA4 over %d pcaps …\n", len(todo))
		if err := references(r, todo); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(r.Path("derived", "tshark"), 0o755); err != nil {
		return err
	}
	var dissect []string
	for _, pcap := range pcaps {
		name := run.DerivedName(pcap)
		_, zeek := os.Stat(r.Path("derived", "ssl", name+".json"))
		if _, err := os.Stat(r.Path("derived", "tshark", name+".csv")); err != nil && zeek == nil {
			dissect = append(dissect, pcap)
		}
	}
	if len(dissect) > 0 {
		fmt.Fprintf(out, "tshark's own JA4 over %d pcaps …\n", len(dissect))
		if err := dissector(r, dissect); err != nil {
			return err
		}
	}
	if err := sql(r, "verify.sql", out); err != nil {
		return err
	}
	if err := sql(r, "tshark.sql", out); err != nil {
		return err
	}
	bad, err := count(r, fmt.Sprintf("SELECT count(*) FROM 'derived/ja4_verify.parquet' WHERE verdict NOT IN ('match', '%s')", knownReferenceDefect))
	if err != nil {
		return err
	}
	var failures []string
	if bad > 0 {
		failures = append(failures, fmt.Sprintf("%d handshakes disagree with the reference, see derived/ja4_verify.parquet", bad))
	}
	records, err := r.Records()
	if err != nil {
		return err
	}
	if len(records) > 0 {
		if err := sql(r, "coverage.sql", out); err != nil {
			return err
		}
		mismatched, err := count(r, "SELECT count(*) FROM 'derived/coverage.parquet' WHERE verdict = 'mismatch'")
		if err != nil {
			return err
		}
		if mismatched > 0 {
			failures = append(failures, fmt.Sprintf("%d handshakes have another JA4 in the records than in the pcap, see derived/coverage.parquet", mismatched))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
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

// references runs the reference implementation over the pcaps in one
// container, in parallel, and writes derived/reference/<name>.json for each.
func references(r run.Run, pcaps []string) error {
	work, err := os.MkdirTemp("", "tlsinv-reference-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var list strings.Builder
	for _, p := range pcaps {
		fmt.Fprintf(&list, "%s %s\n", p, run.DerivedName(p))
	}
	if err := os.WriteFile(work+"/list", []byte(list.String()), 0o644); err != nil {
		return err
	}
	workers, err := docker.Workers()
	if err != nil {
		return err
	}
	_, err = sh.Out("", nil, "docker", "run", "--rm", "--entrypoint", "sh", "-v", r.Dir+":/run:ro", "-v", work+":/work",
		docker.VerifyImage, "-c", `xargs -P `+workers+` -n 2 sh -c '
			python3 /ja4/ja4.py "/run/$1" -J --ja4 > "/work/$2.json" 2> "/work/$2.err"; echo $? > "/work/$2.exit"' _ < /work/list`)
	if err != nil {
		return err
	}
	for _, pcap := range pcaps {
		name := run.DerivedName(pcap)
		code, err := os.ReadFile(work + "/" + name + ".exit")
		if err != nil {
			return fmt.Errorf("%s: reference did not run: %w", pcap, err)
		}
		if strings.TrimSpace(string(code)) != "0" {
			msg, _ := os.ReadFile(work + "/" + name + ".err")
			return fmt.Errorf("%s: reference exit %s: %s", pcap, strings.TrimSpace(string(code)), strings.TrimSpace(string(msg)))
		}
		output, err := os.ReadFile(work + "/" + name + ".json")
		if err != nil {
			return err
		}
		if err := reference(string(output), name, r.Path("derived", "reference", name+".json")); err != nil {
			return err
		}
	}
	return nil
}

// dissector writes, per pcap, the JA4 that Wireshark's TLS dissector computes
// itself (tls.handshake.ja4): a third implementation, besides the plugin and
// FoxIO's Python script, for the cases where those two disagree. tshark stops
// with an error at a partial last packet but has written what came before,
// so its exit code is not a failure here; a missing handshake shows up as
// "zeek only" in derived/ja4_tshark.parquet.
func dissector(r run.Run, pcaps []string) error {
	work, err := os.MkdirTemp("", "tlsinv-tshark-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var list strings.Builder
	for _, p := range pcaps {
		fmt.Fprintf(&list, "%s %s\n", p, run.DerivedName(p))
	}
	if err := os.WriteFile(work+"/list", []byte(list.String()), 0o644); err != nil {
		return err
	}
	workers, err := docker.Workers()
	if err != nil {
		return err
	}
	if _, err := sh.Out("", nil, "docker", "run", "--rm", "--entrypoint", "sh", "-v", r.Dir+":/run:ro", "-v", work+":/work",
		docker.VerifyImage, "-c", `xargs -P `+workers+` -n 2 sh -c '
			tshark -r "/run/$1" -Y "tls.handshake.type == 1" -T fields -E header=y -E separator=, -E quote=d \
				-e ip.src -e ipv6.src -e tcp.srcport -e ip.dst -e ipv6.dst -e tcp.dstport -e tls.handshake.ja4 \
				> "/work/$2.csv" 2> "/work/$2.err"; true' _ < /work/list`); err != nil {
		return err
	}
	for _, pcap := range pcaps {
		name := run.DerivedName(pcap)
		data, err := os.ReadFile(work + "/" + name + ".csv")
		if err != nil {
			return fmt.Errorf("%s: tshark did not run: %w", pcap, err)
		}
		if err := os.WriteFile(r.Path("derived", "tshark", name+".csv"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// reference turns the implementation's output for one pcap into JSON lines.
func reference(output, name, out string) error {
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
	if len(meta.Machines) > 0 {
		return meta.Machines, nil
	}
	return containerMachines(r)
}

// containerMachines takes the hosts of a run that recorded Docker networks
// from its container maps (raw/containers.<UTC>.json, at start, every
// rotation and stop): each container is a host under its name. Between two
// maps an address belongs to the container either of them shows it with; if
// they show it with different containers (a redeploy in between), that
// window is left unlabelled.
func containerMachines(r run.Run) ([]machine, error) {
	maps, err := filepath.Glob(r.Path("raw", "containers.*.json"))
	if err != nil {
		return nil, err
	}
	if len(maps) == 0 {
		return nil, errors.New("meta.json lists no machines and the run has no container maps: there are no host addresses to label by")
	}
	sort.Strings(maps)
	times := make([]float64, len(maps))
	owners := make([]map[string]string, len(maps))
	ips := map[string]bool{}
	for i, path := range maps {
		stamp := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "containers."), ".json")
		t, err := time.Parse("20060102T150405Z", stamp)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		times[i] = float64(t.Unix())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var networks []struct {
			Containers map[string]struct{ Name, IPv4Address string }
		}
		if err := json.Unmarshal(data, &networks); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		owners[i] = map[string]string{}
		for _, n := range networks {
			for _, c := range n.Containers {
				ip, _, _ := strings.Cut(c.IPv4Address, "/")
				owners[i][ip], ips[ip] = c.Name, true
			}
		}
	}
	var machines []machine
	for ip := range ips {
		var open *machine
		for i := range maps {
			name := owners[i][ip]
			if i+1 < len(maps) {
				if next := owners[i+1][ip]; name == "" {
					name = next
				} else if next != "" && next != name {
					fmt.Fprintf(os.Stderr, "%s changes from %s to %s between two maps, left unlabelled there\n", ip, name, next)
					name = ""
				}
			}
			var from, to *float64
			if i > 0 {
				from = &times[i]
			}
			if i+1 < len(maps) {
				to = &times[i+1]
			}
			if open != nil && open.Name == name {
				open.To = to
				continue
			}
			if open != nil {
				machines = append(machines, *open)
				open = nil
			}
			if name != "" {
				open = &machine{Name: name, IP: ip, From: from, To: to}
			}
		}
		if open != nil {
			machines = append(machines, *open)
		}
	}
	sort.Slice(machines, func(i, j int) bool {
		if machines[i].IP != machines[j].IP {
			return machines[i].IP < machines[j].IP
		}
		return machines[j].From != nil && (machines[i].From == nil || *machines[i].From < *machines[j].From)
	})
	return machines, nil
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
