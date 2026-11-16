package kit

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// conn runs commands where a server's runs are. Over ssh every call goes
// through ~/.ssh/config, so jump hosts and connection sharing apply.
type conn struct {
	server *Server
}

func (s *Server) conn() conn { return conn{s} }

// run executes a shell script on the server and returns stdout. A non-zero
// exit becomes an error carrying stderr.
func (c conn) run(script string) (string, error) {
	var cmd *exec.Cmd
	switch c.server.Connection.Type {
	case "ssh":
		cmd = sshCommand(c.server.Connection.Target, script, "-o", "ConnectTimeout=15")
	case "local":
		cmd = exec.Command("sh", "-c", script)
	default:
		return "", fmt.Errorf("connection type %q: use local or ssh", c.server.Connection.Type)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s: %w: %s", c.server.Name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// push copies a local file to path on the server, through stdin.
func (c conn) push(local, path string) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := sshCommand(c.server.Connection.Target, "cat > "+shellQuote(path))
	cmd.Stdin = f
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: copy %s: %w: %s", c.server.Name, local, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// stream runs a script on the server and hands its stdout to read.
func (c conn) stream(script string, read func(io.Reader) error) error {
	cmd := sshCommand(c.server.Connection.Target, script)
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
		return fmt.Errorf("%s: %w: %s", c.server.Name, err, strings.TrimSpace(stderr.String()))
	}
	return readErr
}

func sshCommand(target, script string, options ...string) *exec.Cmd {
	return exec.Command("ssh", append(append([]string{"-o", "BatchMode=yes"}, options...), target, script)...)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
