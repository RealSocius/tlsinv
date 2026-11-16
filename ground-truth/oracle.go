// Package groundtruth records which process opened which TCP connection. It
// needs root and eBPF, which a passive sensor never has, so it is an optional
// source of labels (quality A, see README.md), not part of capture.
package groundtruth

import (
	"bufio"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

//go:embed connect.bt
var connectProgram string

// Oracle streams one JSON line per connection to out until bpftrace exits.
func Oracle(out io.Writer) error {
	cmd := exec.Command("bpftrace", "-e", connectProgram)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// bpftrace writes warnings to stdout, interleaved with the records.
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "{") {
			if _, err := fmt.Fprintln(out, scanner.Text()); err != nil {
				return err
			}
		}
	}
	return cmd.Wait()
}
