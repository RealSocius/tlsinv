// Package attribution records which process opened which TCP connection,
// an optional label source (README.md): it needs root and eBPF.
package attribution

import (
	"bufio"
	_ "embed"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

//go:embed connect.bt
var connectProgram string

// Trace streams one JSON line per connection to oracleRecords until bpftrace
// exits; bpftrace's stderr goes to warnings.
func Trace(oracleRecords, warnings io.Writer) error {
	command := exec.Command("bpftrace", "-e", connectProgram)
	command.Stderr = warnings

	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}

	if err := command.Start(); err != nil {
		return err
	}

	// bpftrace writes warnings to stdout, interleaved with the records.
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "{") {
			continue
		}

		if _, err := fmt.Fprintln(oracleRecords, scanner.Text()); err != nil {
			return err
		}
	}

	return command.Wait()
}
