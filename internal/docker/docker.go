// Package docker wraps the few docker calls the pipeline makes.
package docker

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/RealSocius/tlsinv"
	"github.com/RealSocius/tlsinv/internal/sh"
)

const (
	SensorImage = "tlsinv-sensor"
	VerifyImage = "tlsinv-verify"
	Sensor      = "tlsinv-sensor"
)

var dockerfiles = map[string]string{
	SensorImage: "capture/Dockerfile",
	VerifyImage: "evaluate/verify/Dockerfile",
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
	cmd := exec.Command("docker", "build", "--progress", "plain", "-t", image, ".")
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

func Running(container string) bool {
	state, err := sh.Line("", "docker", "container", "inspect", "-f", "{{.State.Running}}", container)
	return err == nil && state == "true"
}
