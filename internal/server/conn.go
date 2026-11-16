package server

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// On an ssh server tlsinv lives at one fixed place, with the DuckDB CLI it
// queries with next to it; its runs are at Server.Runs.
const (
	remoteDir    = "/opt/tlsinv"
	remoteBinary = remoteDir + "/tlsinv"
)

// Run executes a shell script where the server's runs are and returns
// stdout. Over ssh every call goes through ~/.ssh/config, so jump hosts and
// connection sharing apply. A non-zero exit becomes an error carrying stderr.
func (s *Server) Run(script string) (string, error) {
	var cmd *exec.Cmd
	switch s.Connection.Type {
	case "ssh":
		cmd = sshCommand(s.Connection.Target, script, "-o", "ConnectTimeout=15")
	case "local":
		cmd = exec.Command("sh", "-c", script)
	default:
		return "", fmt.Errorf("connection type %q: use local or ssh", s.Connection.Type)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s: %w: %s", s.Name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// push copies a local file to path on the server, through stdin.
func (s *Server) push(local, path string) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := sshCommand(s.Connection.Target, "cat > "+ShellQuote(path))
	cmd.Stdin = f
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: copy %s: %w: %s", s.Name, local, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// stream runs a script on the server and hands its stdout to read.
func (s *Server) stream(script string, read func(io.Reader) error) error {
	cmd := sshCommand(s.Connection.Target, script)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := read(out)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s: %w: %s", s.Name, err, strings.TrimSpace(stderr.String()))
	}
	return readErr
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
	env := "TLSINV_RUNS=" + ShellQuote(s.Runs) + " PATH=" + remoteDir + ":/usr/sbin:/usr/bin:/sbin:/bin"
	if s.Workers > 0 {
		env += fmt.Sprintf(" TLSINV_WORKERS=%d", s.Workers)
	}
	return "sudo -n env " + env + " " + command
}

func sshCommand(target, script string, options ...string) *exec.Cmd {
	return exec.Command("ssh", append(append([]string{"-o", "BatchMode=yes"}, options...), target, script)...)
}

func ShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
