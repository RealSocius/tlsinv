package transfer

import (
	"io"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

func RemoteStep(config *model.Config, server *model.Server, runID string, step string, arguments ...string) (string, error) {
	processing, err := model.ProcessingServer(config, server)
	if err != nil {
		return "", err
	}

	printed, err := remote.Call(processing, "run_step", append([]string{step, runID}, arguments...)...)
	if err != nil {
		return printed, err
	}

	return printed, Sync(config, server, io.Discard)
}
