package kit

import (
	"archive/zip"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/run"
)

// On an ssh server tlsinv lives at one fixed place, with the DuckDB CLI it
// queries with next to it; its runs are at Server.Runs.
const (
	remoteDir    = "/opt/tlsinv"
	remoteBinary = remoteDir + "/tlsinv"
	// DuckDB is pinned like Zeek: a query result is only comparable across
	// runs if the engine did not change in between.
	duckdbVersion = "v1.5.6"
	duckdbURL     = "https://github.com/duckdb/duckdb/releases/download/" + duckdbVersion + "/duckdb_cli-linux-amd64.zip"
)

// DataDir is where the server's runs can be read on this machine: the runs
// themselves for a local server, a cache of their meta.json and derived/ for
// an ssh server. Raw data never leaves an ssh server.
func (s *Server) DataDir() string {
	if s.Connection.Type == "local" {
		return s.Runs
	}
	return filepath.Join(cacheRoot(), s.Name)
}

func cacheRoot() string {
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, "tlsinv")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic("tlsinv: no home directory for the cache: " + err.Error())
	}
	return filepath.Join(home, ".cache", "tlsinv")
}

func (s *Server) requireSSH(action string) error {
	if s.Connection.Type != "ssh" {
		return fmt.Errorf("%s is a local server; %s is for ssh servers (local runs are recorded with tlsinv capture or the lab)", s.Name, action)
	}
	return nil
}

// sudo prefixes a command to run as root on the server with the runs
// directory set, so every remote tlsinv call sees the same runs.
func (s *Server) sudo(command string) string {
	env := "TLSINV_RUNS=" + shellQuote(s.Runs) + " PATH=" + remoteDir + ":/usr/sbin:/usr/bin:/sbin:/bin"
	if s.Workers > 0 {
		env += fmt.Sprintf(" TLSINV_WORKERS=%d", s.Workers)
	}
	return "sudo -n env " + env + " " + command
}

// Check is one finding of Test.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Test looks at an ssh server without changing anything: can tlsinv reach,
// run and record there.
func Test(s *Server) ([]Check, error) {
	if err := s.requireSSH("test"); err != nil {
		return nil, err
	}
	c := s.conn()
	type check struct{ name, script string }
	checks := []check{
		{"reachable", "hostname; uname -m"},
		{"sudo without password", "sudo -n true && echo yes"},
		{"disk", "p=" + shellQuote(s.Runs) + `; while [ ! -e "$p" ]; do p=$(dirname "$p"); done; df -h "$p" | tail -1 | awk '{print $4 " free of " $2 " at " $6}'`},
		{"tlsinv", remoteBinary + " version"},
	}
	if s.Capture.Interface != "" {
		checks = append(checks, check{"interface " + s.Capture.Interface, "ip -br link show " + shellQuote(s.Capture.Interface)})
	}
	for _, n := range s.Capture.Networks {
		checks = append(checks, check{"network " + n, "sudo -n docker network ls --filter driver=bridge --format '{{.Name}}' | " +
			"while read -r m; do case $m in " + n + ") echo $m;; esac; done | awk '{print} END {exit NR != 1}'"})
	}
	if s.Capture.Oracle {
		checks = append(checks, check{"bpftrace (oracle)", "bpftrace --version"})
	}
	if s.Capture.Native {
		checks = append(checks,
			check{"tcpdump", "tcpdump --version 2>&1 | head -1"},
			check{"systemd-run", "systemd-run --version | head -1"})
	} else {
		checks = append(checks,
			check{"docker", "sudo -n docker info --format '{{.ServerVersion}}'"},
			check{"internet (image build)", "curl -sS -m 8 -o /dev/null -w '%{http_code}' https://registry-1.docker.io/v2/"},
			check{"duckdb", remoteDir + "/duckdb --version"},
			check{"sensor image", "sudo -n docker image inspect tlsinv-sensor --format '{{.Id}}'"})
	}
	if s.Capture.Interface != "" || len(s.Capture.Networks) > 0 {
		checks = append(checks, check{"sensor", "sudo -n " + remoteBinary + " capture status"})
	}
	// One connection for all checks: each runs in its own subshell, and its
	// exit code and output come back framed by markers.
	var script strings.Builder
	for i, ch := range checks {
		fmt.Fprintf(&script, "echo '@@%d'; ( %s ) 2>&1; rc=$?; echo; echo \"@@rc $rc\"\n", i, ch.script)
	}
	res, err := c.run(script.String())
	if err != nil && res == "" {
		return []Check{{Name: "reachable", OK: false, Detail: LastLine(err.Error())}}, nil
	}
	results := map[int]Check{}
	current, lines := -1, []string(nil)
	for _, line := range strings.Split(res, "\n") {
		switch {
		case strings.HasPrefix(line, "@@rc "):
			if current >= 0 {
				results[current] = Check{Name: checks[current].name, OK: strings.TrimPrefix(line, "@@rc ") == "0",
					Detail: strings.Join(strings.Fields(strings.Join(lines, " ")), " ")}
			}
			current, lines = -1, nil
		case strings.HasPrefix(line, "@@"):
			if n, err := strconv.Atoi(line[2:]); err == nil {
				current, lines = n, nil
			}
		case current >= 0:
			lines = append(lines, line)
		}
	}
	var out []Check
	for i, ch := range checks {
		c, ok := results[i]
		if !ok {
			c = Check{Name: ch.name, Detail: "no result from the server"}
		}
		out = append(out, c)
	}
	return out, nil
}

// Deploy installs the linux/amd64 tlsinv binary given and, if missing,
// builds the sensor image on the server.
func Deploy(s *Server, binary string, progress io.Writer) error {
	if err := s.requireSSH("deploy"); err != nil {
		return err
	}
	c := s.conn()
	fmt.Fprintln(progress, "copying", binary)
	if err := c.push(binary, "/tmp/tlsinv.new"); err != nil {
		return err
	}
	if _, err := c.run("sudo -n install -D -m 755 /tmp/tlsinv.new " + remoteBinary + " && rm /tmp/tlsinv.new && sudo -n mkdir -p " + shellQuote(s.Runs)); err != nil {
		return err
	}
	version, err := c.run(remoteBinary + " version")
	if err != nil {
		return err
	}
	fmt.Fprintln(progress, "installed", strings.TrimSpace(version))
	if s.Capture.Native {
		fmt.Fprintln(progress, "native capture host: tcpdump records, processing happens on", s.Processing)
		return nil
	}
	if _, err := c.run(remoteDir + "/duckdb --version"); err != nil {
		local, err := duckdbBinary(progress)
		if err != nil {
			return err
		}
		if err := c.push(local, "/tmp/duckdb.new"); err != nil {
			return err
		}
		if _, err := c.run("sudo -n install -m 755 /tmp/duckdb.new " + remoteDir + "/duckdb && rm /tmp/duckdb.new"); err != nil {
			return err
		}
		fmt.Fprintln(progress, "installed duckdb", duckdbVersion)
	}
	if _, err := c.run("sudo -n docker image inspect tlsinv-sensor >/dev/null 2>&1"); err == nil {
		fmt.Fprintln(progress, "sensor image present")
		return nil
	}
	fmt.Fprintln(progress, "building the sensor image on the server (compiles the JA4 plugin, takes minutes)")
	if _, err := c.run("sudo -n " + remoteBinary + " build"); err != nil {
		return err
	}
	fmt.Fprintln(progress, "sensor image built")
	return nil
}

func Start(s *Server) (string, error) {
	if err := s.requireSSH("start"); err != nil {
		return "", err
	}
	var specs []string
	if s.Capture.Interface != "" {
		specs = append(specs, shellQuote(s.Capture.Interface))
	}
	for _, n := range s.Capture.Networks {
		specs = append(specs, shellQuote("docker:"+n))
	}
	if len(specs) == 0 {
		return "", fmt.Errorf("%s has no capture interface or network configured", s.Name)
	}
	rotate := s.Capture.Rotate
	if rotate == "" {
		rotate = "5m"
	}
	flags := " --rotate " + shellQuote(rotate)
	if s.Capture.Native {
		flags += " --native"
	}
	if sample := s.Capture.Sample; sample != nil {
		flags += " --sample-every " + shellQuote(sample.Every) + " --sample-for " + shellQuote(sample.For)
	}
	if s.Capture.Oracle {
		flags += " --oracle"
	}
	out, err := s.conn().run(s.sudo(remoteBinary + " capture start " + strings.Join(specs, " ") + flags))
	return strings.TrimSpace(out), err
}

func Stop(s *Server) error {
	if err := s.requireSSH("stop"); err != nil {
		return err
	}
	_, err := s.conn().run("sudo -n " + remoteBinary + " capture stop")
	return err
}

func Status(s *Server) (string, error) {
	if err := s.requireSSH("status"); err != nil {
		return "", err
	}
	out, err := s.conn().run("sudo -n " + remoteBinary + " capture status")
	return strings.TrimSpace(out), err
}

// RemoteStep runs one pipeline step where the server's runs are processed,
// then refreshes the cache.
func RemoteStep(cfg *Config, s *Server, runID string, step Step, args ...string) (string, error) {
	where, err := cfg.processor(s)
	if err != nil {
		return "", err
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	out, err := where.conn().run(where.sudo(remoteBinary + " " + string(step) + " " + shellQuote(runID) + " " + strings.Join(quoted, " ")))
	if err != nil {
		return out, err
	}
	return out, Sync(cfg, s, io.Discard)
}

// processor is the server that processes s's pcaps: s itself, or the one it
// names under processing.
func (c *Config) processor(s *Server) (*Server, error) {
	if s.Processing == "" {
		return s, nil
	}
	p, err := c.Server(s.Processing)
	if err != nil {
		return nil, err
	}
	if err := p.requireSSH("processing"); err != nil {
		return nil, err
	}
	return p, nil
}

// cached is what a sync copies from each run: enough to evaluate and show
// it, nothing raw.
var cached = []string{run.MetaFile, run.RecordingMarker, run.SSL, run.Labelled,
	run.JA4Verify, run.Coverage, run.CaptureLoss,
	run.PerHostDay, run.Gaps, run.Provenance}

// Sync processes new pcaps and copies each run's meta.json and derived
// tables into the local cache. A capture host with a processing server first
// has its completed pcaps sealed and copied there.
func Sync(cfg *Config, s *Server, progress io.Writer) error {
	if err := s.requireSSH("sync"); err != nil {
		return err
	}
	where, err := cfg.processor(s)
	if err != nil {
		return err
	}
	if where != s {
		if err := relay(s, where, progress); err != nil {
			return err
		}
	}
	return processAndCache(where, s.DataDir(), progress)
}

// processAndCache processes on s and caches its runs' tables in dir.
func processAndCache(s *Server, dir string, progress io.Writer) error {
	c := s.conn()
	fmt.Fprintln(progress, "processing on", s.Name)
	// A run without pcaps or records (an aborted start) has nothing to process; any
	// other failure is reported, not swallowed.
	if out, err := c.run("cd " + shellQuote(s.Runs) + ` && failed=0; for d in ` + run.DirPattern + `/; do
			[ -n "$(find "$d/` + run.Raw + `" \( -name '*.pcap' -o -name '*.log.gz' \) 2>/dev/null | head -1)" ] || continue
			` + s.sudo(remoteBinary+` process "$PWD/$d"`) + ` >/dev/null 2>/tmp/tlsinv-process.err || { failed=1; echo "${d%/}: $(tail -1 /tmp/tlsinv-process.err)"; }
		done; exit $failed`); err != nil {
		return fmt.Errorf("processing on %s failed: %s", s.Name, strings.TrimSpace(out))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// A run that stopped recording on the server must stop here too.
	markers, err := filepath.Glob(filepath.Join(dir, "*", run.RecordingMarker))
	if err != nil {
		return err
	}
	for _, m := range markers {
		if err := os.Remove(m); err != nil {
			return err
		}
	}
	var find []string
	for _, f := range cached {
		find = append(find, "-path "+shellQuote("./*/"+f))
	}
	// One stream of "<size> <path>" lines, each followed by exactly that many
	// bytes. tar would do, but GNU tar fails with ENOSYS on some files under
	// newer kernels where stat and cat do not.
	script := "cd " + shellQuote(s.Runs) + " && files=$(find . -mindepth 2 -maxdepth 3 \\( " + strings.Join(find, " -o ") +
		` \) -type f) && printf '%s\n' "$files" | while read -r f; do [ -n "$f" ] || continue; echo "$(stat -c %s "$f") $f"; cat "$f"; done`
	files := 0
	err = c.stream(script, func(r io.Reader) error {
		br := bufio.NewReader(r)
		for {
			header, err := br.ReadString('\n')
			if errors.Is(err, io.EOF) && header == "" {
				return nil
			}
			if err != nil {
				return err
			}
			sizeText, name, ok := strings.Cut(strings.TrimSpace(header), " ")
			size, convErr := strconv.ParseInt(sizeText, 10, 64)
			if !ok || convErr != nil {
				return fmt.Errorf("sync from %s: bad header %q", s.Name, header)
			}
			target := filepath.Join(dir, filepath.Clean(name))
			if !strings.HasPrefix(target, dir+string(filepath.Separator)) {
				return fmt.Errorf("refusing %s from %s: outside the cache", name, s.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.Create(target + ".tmp")
			if err != nil {
				return err
			}
			if _, err := io.CopyN(f, br, size); err != nil {
				f.Close()
				return fmt.Errorf("sync from %s: %s: %w", s.Name, name, err)
			}
			if err := f.Close(); err != nil {
				return err
			}
			if err := os.Rename(target+".tmp", target); err != nil {
				return err
			}
			files++
		}
	})
	if err != nil {
		return err
	}
	counts, err := c.run("cd " + shellQuote(s.Runs) + " && for d in " + run.DirPattern + "/; do echo \"${d%/} $(find \"$d/" + run.Raw + "\" -name '*.pcap' 2>/dev/null | wc -l)\"; done")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(counts), "\n") {
		if id, n, ok := strings.Cut(line, " "); ok {
			if err := os.WriteFile(filepath.Join(dir, id, pcapCountFile), []byte(strings.TrimSpace(n)), 0o644); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	fmt.Fprintf(progress, "synced %d files into %s\n", files, dir)
	return nil
}

// pcapCountFile holds, in the cache, how many pcaps the run has on the
// server, since the pcaps themselves are not copied.
const pcapCountFile = ".pcaps"

// PrintChecks writes one line per check and returns how many failed.
func PrintChecks(w io.Writer, checks []Check) int {
	failed := 0
	for _, c := range checks {
		mark := "ok  "
		if !c.OK {
			mark, failed = "FAIL", failed+1
		}
		fmt.Fprintf(w, "%s %-24s %s\n", mark, c.Name, c.Detail)
	}
	return failed
}

func LastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// LinuxBinary is the linux/amd64 tlsinv to deploy: $TLSINV_LINUX, or
// tlsinv-linux-amd64 next to this binary.
func LinuxBinary() (string, error) {
	if path := os.Getenv("TLSINV_LINUX"); path != "" {
		return path, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(self), "tlsinv-linux-amd64")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no linux binary at %s; build it: GOOS=linux GOARCH=amd64 go build -o %s ./cmd/tlsinv", path, path)
	}
	return path, nil
}

// duckdbBinary downloads the pinned linux/amd64 DuckDB CLI once into the
// cache and returns its path.
func duckdbBinary(progress io.Writer) (string, error) {
	path := filepath.Join(cacheRoot(), "duckdb-"+duckdbVersion+"-linux-amd64")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	fmt.Fprintln(progress, "downloading duckdb", duckdbVersion, "for the server")
	resp, err := http.Get(duckdbURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", duckdbURL, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if f.Name != "duckdb" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		out, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			return "", err
		}
		if err := out.Close(); err != nil {
			return "", err
		}
		return path, os.Rename(path+".tmp", path)
	}
	return "", fmt.Errorf("%s has no duckdb binary", duckdbURL)
}

// Remove takes tlsinv off a server: the sensor, its images, the binaries.
// The runs stay: they are data, and deleting them is a separate decision.
func Remove(s *Server, progress io.Writer) error {
	if err := s.requireSSH("remove"); err != nil {
		return err
	}
	c := s.conn()
	if _, err := c.run("sudo -n " + remoteBinary + " capture status 2>/dev/null | grep -qv '^not running$' && sudo -n " + remoteBinary + " capture stop; true"); err != nil {
		return err
	}
	if _, err := c.run("sudo -n docker rmi -f tlsinv-sensor tlsinv-verify >/dev/null 2>&1; sudo -n rm -rf " + remoteDir); err != nil {
		return err
	}
	fmt.Fprintf(progress, "removed tlsinv from %s; runs kept in %s\n", s.Name, s.Runs)
	return nil
}
