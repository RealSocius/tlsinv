package lifecycle

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/RealSocius/tlsinv/capture/dockernet"
	"github.com/RealSocius/tlsinv/run"
)

// mapContainers writes the networks' containers and every container's image
// into the run, so each handshake can be attributed with the map of its time.
func mapContainers(recording run.Run, networks []string, progress io.Writer) error {
	snapshot, err := dockernet.Inspect(networks)
	if err != nil {
		return err
	}

	for _, network := range snapshot.Missing {
		fmt.Fprintf(progress, "network %s no longer exists, left out of the container map\n", network)
	}

	if snapshot.Containers == nil {
		return nil
	}

	stamp := time.Now().UTC().Format(run.StampLayout)
	if err := os.WriteFile(recording.Path(run.ImageList(stamp)), snapshot.Images, 0o644); err != nil {
		return err
	}

	return os.WriteFile(recording.Path(run.ContainerMap(stamp)), snapshot.Containers, 0o644)
}
