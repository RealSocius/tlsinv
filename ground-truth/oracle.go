// Package groundtruth records which process opened which TCP connection. It
// needs root and eBPF, which a passive sensor never has, so it is an optional
// source of labels (quality A, see README.md), not part of capture.
package groundtruth

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/RealSocius/tlsinv"
)

// Oracle streams one JSON line per connection to out until bpftrace exits.
func Oracle(out io.Writer) error {
	program, err := tlsinv.Files.ReadFile("ground-truth/connect.bt")
	if err != nil {
		return err
	}
	cmd := exec.Command("bpftrace", "-e", string(program))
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
