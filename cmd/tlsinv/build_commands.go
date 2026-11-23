package main

import (
	"fmt"
	"os"

	"github.com/RealSocius/tlsinv/capture/container"
	"github.com/RealSocius/tlsinv/evaluate"
	"github.com/RealSocius/tlsinv/internal/tool/docker"
	"github.com/RealSocius/tlsinv/run"
)

// buildImages builds the sensor image, then the verify image; build logs go
// to stderr, one "built <image>" line per image to stdout.
func buildImages() error {
	for _, image := range []struct {
		name       string
		dockerfile []byte
	}{
		{docker.SensorImage, container.Dockerfile},
		{docker.VerifyImage, evaluate.VerifyDockerfile},
	} {
		fmt.Fprintln(os.Stderr, "building", image.name)
		if err := docker.Build(image.name, image.dockerfile, os.Stderr); err != nil {
			return err
		}

		fmt.Println("built", image.name)
	}

	return nil
}

// printVersion prints the commit this binary was built from and whether the
// tree was dirty.
func printVersion() error {
	code, err := run.CurrentCode()
	if err != nil {
		return err
	}

	fmt.Printf("tlsinv %s dirty=%t\n", code.Commit, code.Dirty)

	return nil
}
