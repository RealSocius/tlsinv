package pipeline

import (
	"errors"
	"fmt"
	"io"

	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/server"
)

// Refresh brings a server's processed data up to date.
func Refresh(config *server.Config, dataServer *server.Server, progress io.Writer) error {
	return LocationOf(dataServer).Refresh(config, progress)
}

// processRecording processes the completed pcaps of every local run still
// recording.
func processRecording(config *server.Config, dataServer *server.Server, progress io.Writer) error {
	statuses, err := Runs(dataServer)
	if err != nil {
		return err
	}

	for _, status := range statuses {
		if status.State != StateRecording {
			continue
		}

		stepOutput, err := RunStep(config, dataServer, status.Run, StepProcess)
		fmt.Fprint(progress, stepOutput)
		if errors.Is(err, ingest.ErrNothingCompleted) {
			continue
		}

		if err != nil {
			return fmt.Errorf("%s: %w", status.ID(), err)
		}
	}

	return nil
}
