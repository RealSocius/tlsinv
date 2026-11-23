package lifecycle

import (
	"os"

	"github.com/RealSocius/tlsinv/capture/systemd"
	"github.com/RealSocius/tlsinv/run"
)

// startOracle runs 'tlsinv oracle' as a systemd unit into the run.
func startOracle(recording run.Run) error {
	tlsinvBinary, err := os.Executable()
	if err != nil {
		return err
	}

	hostname, err := os.Hostname()
	if err != nil {
		return err
	}

	return systemd.Run(
		"--unit="+oracleUnit,
		"--description=tlsinv oracle "+recording.Directory,
		"--property=Restart=always",
		"--property=StandardOutput=append:"+recording.Path(run.OracleFile(hostname)),
		"--property=StandardError=append:"+recording.Path(run.LiveDirectory(""), "oracle.err"),
		tlsinvBinary, "oracle",
	)
}
