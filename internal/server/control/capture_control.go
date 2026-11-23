// Package control starts, stops and reports the sensor on an ssh server.
package control

import (
	"fmt"
	"strings"

	capturemodel "github.com/RealSocius/tlsinv/capture/model"
	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

func Start(server *model.Server) (string, error) {
	if err := model.RequireSSH(server, "start"); err != nil {
		return "", err
	}

	arguments, err := startArguments(server)
	if err != nil {
		return "", err
	}

	printed, err := remote.Call(server, "start_capture", arguments...)

	return strings.TrimSpace(printed), err
}

// startArguments are those of tlsinv capture start: the devices, then the
// flags.
func startArguments(server *model.Server) ([]string, error) {
	var devices []string
	if server.Capture.Interface != "" {
		devices = append(devices, server.Capture.Interface)
	}

	for _, network := range server.Capture.Networks {
		devices = append(devices, capturemodel.NetworkPrefix+network)
	}

	if len(devices) == 0 {
		return nil, fmt.Errorf("%s has no capture interface or network configured", server.Name)
	}

	rotate := server.Capture.Rotate
	if rotate == "" {
		rotate = "5m"
	}

	arguments := append(devices, "--rotate", rotate)
	if server.Capture.Native {
		arguments = append(arguments, "--native")
	}

	if sample := server.Capture.Sample; sample != nil {
		arguments = append(arguments, "--sample-every", sample.Every, "--sample-for", sample.For)
	}

	if server.Capture.Oracle {
		arguments = append(arguments, "--oracle")
	}

	return arguments, nil
}

func Stop(server *model.Server) error {
	if err := model.RequireSSH(server, "stop"); err != nil {
		return err
	}

	_, err := remote.Call(server, "stop_capture")

	return err
}

func Status(server *model.Server) (string, error) {
	if err := model.RequireSSH(server, "status"); err != nil {
		return "", err
	}

	statusLine, err := remote.Call(server, "capture_status")

	return strings.TrimSpace(statusLine), err
}
