// Package docker wraps the few docker calls the pipeline makes.
package docker

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv"
	"github.com/RealSocius/tlsinv/internal/sh"
	"github.com/RealSocius/tlsinv/run"
)

const (
	SensorImage = "tlsinv-sensor"
	VerifyImage = "tlsinv-verify"
	BoostImage  = "tlsinv-boost"
	Sensor      = "tlsinv-sensor"
)

var dockerfiles = map[string]string{
	SensorImage: "capture/Dockerfile",
	VerifyImage: "evaluate/verify/Dockerfile",
	BoostImage:  "resolve/boost/Dockerfile",
}

// Build builds an image from the Dockerfile embedded in the binary, so a host
// with nothing but the binary can build it. Docker's build log goes to
// progress: the first sensor build compiles the JA4 plugin and takes minutes.
func Build(image string, progress io.Writer) error {
	dockerfile, err := tlsinv.Files.ReadFile(dockerfiles[image])
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tlsinv-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), dockerfile, 0o644); err != nil {
		return err
	}
	cmd := exec.Command("docker", "build", "-t", image, ".")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = progress, progress
	return cmd.Run()
}

func ImageID(image string) (string, error) {
	return sh.Line("", "docker", "image", "inspect", image, "--format", "{{.Id}}")
}

func Exists(container string) bool {
	_, err := sh.Out("", nil, "docker", "container", "inspect", container)
	return err == nil
}

// Workers is how many pcaps are processed at once: $TLSINV_WORKERS, or all
// cores. A host that carries other machines, such as a hypervisor, sets a
// small number so processing does not take their CPU.
func Workers() (string, error) {
	v := os.Getenv("TLSINV_WORKERS")
	if v == "" {
		return `"$(nproc)"`, nil
	}
	if n, err := strconv.Atoi(v); err != nil || n < 1 {
		return "", fmt.Errorf("TLSINV_WORKERS=%q: use a whole number of at least 1", v)
	}
	return v, nil
}

// EnsureImage builds image unless it exists.
func EnsureImage(image string) error {
	if _, err := ImageID(image); err != nil {
		return Build(image, io.Discard)
	}
	return nil
}

// EachPcap runs script over the pcaps of runDir in one container of image, in
// parallel: started one container per file, the container start dominated.
// The script gets the pcap under /run as $1 and its derived name as $2, and
// writes into /work, which done reads before it is removed.
func EachPcap(image, runDir, workPrefix string, pcaps []string, script string, done func(work string) error) error {
	work, err := os.MkdirTemp("", workPrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var list strings.Builder
	for _, p := range pcaps {
		fmt.Fprintf(&list, "%s %s\n", p, run.DerivedName(p))
	}
	if err := os.WriteFile(filepath.Join(work, "list"), []byte(list.String()), 0o644); err != nil {
		return err
	}
	workers, err := Workers()
	if err != nil {
		return err
	}
	xargs := `xargs -P ` + workers + ` -n 2 sh -c '` + script + `' _ < /work/list`
	runDirMount, workMount := runDir+":/run:ro", work+":/work"
	args := []string{"run", "--rm", "-v", runDirMount, "-v", workMount, image, "sh", "-c", xargs}
	if image == VerifyImage {
		// Its entrypoint is the reference script.
		args = []string{"run", "--rm", "--entrypoint", "sh", "-v", runDirMount, "-v", workMount, image, "-c", xargs}
	}
	if _, err := sh.Out("", nil, "docker", args...); err != nil {
		return err
	}
	return done(work)
}
