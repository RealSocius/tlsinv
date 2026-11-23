// Package shell runs the external tools the pipeline is built from.
package shell

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Out runs program in directory and returns its stdout.
// A non-zero exit becomes an error that carries stderr.
func Out(directory string, stdin io.Reader, program string, arguments ...string) (string, error) {
	command := exec.Command(program, arguments...)
	command.Dir = directory
	command.Stdin = stdin

	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", program, strings.Join(arguments, " "), err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

// Line is Out trimmed, for programs that print one value.
func Line(directory string, program string, arguments ...string) (string, error) {
	stdout, err := Out(directory, nil, program, arguments...)

	return strings.TrimSpace(stdout), err
}

// Quote quotes argument for a POSIX shell.
func Quote(argument string) string {
	return "'" + strings.ReplaceAll(argument, "'", `'\''`) + "'"
}
