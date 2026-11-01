// Package sh runs the external tools the pipeline is built from.
package sh

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Out runs name in dir and returns stdout. A non-zero exit becomes an error
// that carries stderr.
func Out(dir string, stdin io.Reader, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Line is Out trimmed, for commands that print one value.
func Line(dir string, name string, args ...string) (string, error) {
	out, err := Out(dir, nil, name, args...)
	return strings.TrimSpace(out), err
}
