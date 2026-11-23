// Package docker wraps the few docker calls the pipeline makes.
package docker

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// Images tlsinv builds.
const (
	SensorImage = "tlsinv-sensor"
	VerifyImage = "tlsinv-verify"
	BoostImage  = "tlsinv-boost"
)

// Build builds image from a Dockerfile embedded in the binary.
//
// Steps:
//   - Write the Dockerfile into a temporary build context, so a host with
//     nothing but the binary can build it.
//   - Stream docker's build log to progress: the first sensor build compiles
//     the JA4 plugin and takes minutes.
func Build(image string, dockerfile []byte, progress io.Writer) error {
	buildContext, err := os.MkdirTemp("", "tlsinv-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(buildContext)

	if err := os.WriteFile(filepath.Join(buildContext, "Dockerfile"), dockerfile, 0o644); err != nil {
		return err
	}

	command := exec.Command("docker", "build", "-t", image, ".")
	command.Dir = buildContext
	command.Stdout, command.Stderr = progress, progress

	return command.Run()
}

// EnsureImage builds image silently unless it already exists.
func EnsureImage(image string, dockerfile []byte) error {
	if _, err := ImageID(image); err != nil {
		return Build(image, dockerfile, io.Discard)
	}

	return nil
}

func ImageID(image string) (string, error) {
	return shell.Line("", "docker", "image", "inspect", image, "--format", "{{.Id}}")
}
