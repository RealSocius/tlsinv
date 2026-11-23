package docker

import "github.com/RealSocius/tlsinv/internal/tool/shell"

// Sensor is the capture container, named like its image.
const Sensor = SensorImage

func Exists(container string) bool {
	_, err := shell.Out("", nil, "docker", "container", "inspect", container)

	return err == nil
}
