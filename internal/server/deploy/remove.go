package deploy

import (
	"fmt"
	"io"

	capturemodel "github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

func Remove(server *model.Server, progress io.Writer) error {
	if err := model.RequireSSH(server, "remove"); err != nil {
		return err
	}

	if _, err := remote.Call(server, "stop_running_capture", capturemodel.NotRunning); err != nil {
		return err
	}

	if _, err := remote.Call(server, "uninstall"); err != nil {
		return err
	}

	fmt.Fprintf(progress, "removed tlsinv from %s; runs kept in %s\n", server.Name, server.Runs)

	return nil
}
