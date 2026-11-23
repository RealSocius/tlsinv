package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// EachPcap runs script over pcaps in one container of image, in parallel.
//
// Steps:
//   - Write "<pcap> <derived name>" per pcap to /work/list.
//   - xargs runs script once per pair with Workers() in parallel: one
//     container per file would be dominated by the container start.
//   - done reads /work before it is removed.
//
// Script:
//   - $1: the pcap, relative to runDirectory mounted read-only at /run.
//   - $2: its derived name.
//   - Writes into /work.
func EachPcap(
	image string,
	runDirectory string,
	workPrefix string,
	pcaps []string,
	derivedName func(pcap string) string,
	script string,
	done func(work string) error,
) error {
	work, err := os.MkdirTemp("", workPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	var pcapList strings.Builder
	for _, pcap := range pcaps {
		fmt.Fprintf(&pcapList, "%s %s\n", pcap, derivedName(pcap))
	}

	if err := os.WriteFile(filepath.Join(work, "list"), []byte(pcapList.String()), 0o644); err != nil {
		return err
	}

	workerCount, err := workers()
	if err != nil {
		return err
	}

	xargs := `xargs -P ` + workerCount + ` -n 2 sh -c '` + script + `' _ < /work/list`
	// The verify image's entrypoint is the reference script, not a shell.
	arguments := []string{
		"run", "--rm",
		"--entrypoint", "sh",
		"-v", runDirectory + ":/run:ro",
		"-v", work + ":/work",
		image,
		"-c", xargs,
	}

	if _, err := shell.Out("", nil, "docker", arguments...); err != nil {
		return err
	}

	return done(work)
}

// CheckExit fails unless the exit file a per-pcap script wrote for pcap
// holds 0; the error quotes the tool's messages from errorsPath.
func CheckExit(exitPath, errorsPath, pcap, tool string) error {
	exitCode, err := os.ReadFile(exitPath)
	if err != nil {
		return fmt.Errorf("%s: %s did not run: %w", pcap, tool, err)
	}

	if strings.TrimSpace(string(exitCode)) == "0" {
		return nil
	}

	toolErrors, _ := os.ReadFile(errorsPath)

	return fmt.Errorf("%s: %s exit %s: %s", pcap, tool, strings.TrimSpace(string(exitCode)), strings.TrimSpace(string(toolErrors)))
}

// workers is TLSINV_WORKERS as an xargs -P value, all cores when unset; a
// hypervisor sets a small number so processing leaves its machines' CPU.
func workers() (string, error) {
	configured := os.Getenv("TLSINV_WORKERS")
	if configured == "" {
		return `"$(nproc)"`, nil
	}

	if count, err := strconv.Atoi(configured); err != nil || count < 1 {
		return "", fmt.Errorf("TLSINV_WORKERS=%q: use a whole number of at least 1", configured)
	}

	return configured, nil
}
