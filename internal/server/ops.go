package server

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/capture"
	"github.com/RealSocius/tlsinv/internal/docker"
)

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
	checks := serverChecks(s)
	// One connection for all checks: each runs in its own subshell, and its
	// exit code and output come back framed by markers.
	var script strings.Builder
	for i, ch := range checks {
		fmt.Fprintf(&script, "echo '@@%d'; ( %s ) 2>&1; rc=$?; echo; echo \"@@rc $rc\"\n", i, ch.script)
	}
	res, err := s.Run(script.String())
	if err != nil && res == "" {
		return []Check{{Name: "reachable", OK: false, Detail: LastLine(err.Error())}}, nil
	}
	results := parseChecks(res, checks)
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

type check struct{ name, script string }

func serverChecks(s *Server) []check {
	checks := []check{
		{"reachable", "hostname; uname -m"},
		{"sudo without password", "sudo -n true && echo yes"},
		{"disk", "p=" + ShellQuote(s.Runs) + `; while [ ! -e "$p" ]; do p=$(dirname "$p"); done; df -h "$p" | tail -1 | awk '{print $4 " free of " $2 " at " $6}'`},
		{"tlsinv", remoteBinary + " version"},
	}
	if s.Capture.Interface != "" {
		checks = append(checks, check{"interface " + s.Capture.Interface, "ip -br link show " + ShellQuote(s.Capture.Interface)})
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
			check{"sensor image", "sudo -n docker image inspect " + docker.SensorImage + " --format '{{.Id}}'"})
	}
	if s.Capture.Interface != "" || len(s.Capture.Networks) > 0 {
		checks = append(checks, check{"sensor", "sudo -n " + remoteBinary + " capture status"})
	}
	return checks
}

func parseChecks(res string, checks []check) map[int]Check {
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
	return results
}

// Start starts the sensor on an ssh server and returns what it printed.
func Start(s *Server) (string, error) {
	if err := s.requireSSH("start"); err != nil {
		return "", err
	}
	var specs []string
	if s.Capture.Interface != "" {
		specs = append(specs, ShellQuote(s.Capture.Interface))
	}
	for _, n := range s.Capture.Networks {
		specs = append(specs, ShellQuote(capture.NetworkPrefix+n))
	}
	if len(specs) == 0 {
		return "", fmt.Errorf("%s has no capture interface or network configured", s.Name)
	}
	rotate := s.Capture.Rotate
	if rotate == "" {
		rotate = "5m"
	}
	flags := " --rotate " + ShellQuote(rotate)
	if s.Capture.Native {
		flags += " --native"
	}
	if sample := s.Capture.Sample; sample != nil {
		flags += " --sample-every " + ShellQuote(sample.Every) + " --sample-for " + ShellQuote(sample.For)
	}
	if s.Capture.Oracle {
		flags += " --oracle"
	}
	out, err := s.Run(s.sudo(remoteBinary + " capture start " + strings.Join(specs, " ") + flags))
	return strings.TrimSpace(out), err
}

// Stop stops the sensor on an ssh server.
func Stop(s *Server) error {
	if err := s.requireSSH("stop"); err != nil {
		return err
	}
	_, err := s.Run("sudo -n " + remoteBinary + " capture stop")
	return err
}

// Status is the sensor state on an ssh server.
func Status(s *Server) (string, error) {
	if err := s.requireSSH("status"); err != nil {
		return "", err
	}
	out, err := s.Run("sudo -n " + remoteBinary + " capture status")
	return strings.TrimSpace(out), err
}

// RemoteStep runs one pipeline step where the server's runs are processed,
// then refreshes the cache.
func RemoteStep(cfg *Config, s *Server, runID string, step string, args ...string) (string, error) {
	where, err := cfg.processor(s)
	if err != nil {
		return "", err
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = ShellQuote(a)
	}
	out, err := where.Run(where.sudo(remoteBinary + " " + step + " " + ShellQuote(runID) + " " + strings.Join(quoted, " ")))
	if err != nil {
		return out, err
	}
	return out, Sync(cfg, s, io.Discard)
}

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

// LastLine is the last line of s, trimmed.
func LastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
