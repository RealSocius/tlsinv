// Package deploy installs tlsinv on an ssh server and removes it again.
package deploy

import (
	"fmt"
	"io"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

const (
	stagedBinary = "/tmp/tlsinv.new"
	stagedDuckdb = "/tmp/duckdb.new"
)

func Deploy(server *model.Server, binary string, progress io.Writer) error {
	if err := model.RequireSSH(server, "deploy"); err != nil {
		return err
	}

	fmt.Fprintln(progress, "copying", binary)
	if err := installStaged(server, binary, stagedBinary, "install_tlsinv"); err != nil {
		return err
	}

	version, err := remote.Call(server, "tlsinv_version")
	if err != nil {
		return err
	}

	fmt.Fprintln(progress, "installed", strings.TrimSpace(version))
	if server.Capture.Native {
		fmt.Fprintln(progress, "native capture host: tcpdump records, processing happens on", server.Processing)
		return nil
	}

	if _, err := remote.Call(server, "duckdb_version"); err != nil {
		if err := installDuckdb(server, progress); err != nil {
			return err
		}
	}

	if _, err := remote.Call(server, "sensor_image_present"); err == nil {
		fmt.Fprintln(progress, "sensor image present")
		return nil
	}

	fmt.Fprintln(progress, "building the sensor image on the server (compiles the JA4 plugin, takes minutes)")
	if _, err := remote.Call(server, "build_sensor_image"); err != nil {
		return err
	}

	fmt.Fprintln(progress, "sensor image built")

	return nil
}

// installDuckdb installs the pinned DuckDB CLI next to tlsinv.
func installDuckdb(server *model.Server, progress io.Writer) error {
	local, err := duckdbBinary(progress)
	if err != nil {
		return err
	}

	if err := installStaged(server, local, stagedDuckdb, "install_duckdb"); err != nil {
		return err
	}

	fmt.Fprintln(progress, "installed duckdb", duckdbVersion)

	return nil
}

// installStaged copies a local binary to staged on the server, then has the
// remote.sh function installFunction move it into place.
func installStaged(server *model.Server, local, staged, installFunction string) error {
	if err := remote.Push(server, local, staged); err != nil {
		return err
	}

	_, err := remote.Call(server, installFunction, staged)

	return err
}
