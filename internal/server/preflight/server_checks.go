package preflight

import (
	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

// pendingCheck is one check before it ran, with the remote.sh call that
// performs it.
type pendingCheck struct{ name, call string }

func serverChecks(server *model.Server) []pendingCheck {
	checks := []pendingCheck{
		{"reachable", "check_reachable"},
		{"sudo without password", "check_sudo"},
		{"disk", "check_disk"},
		{"tlsinv", "tlsinv_version"},
	}

	if server.Capture.Interface != "" {
		checks = append(checks, pendingCheck{"interface " + server.Capture.Interface, remote.FunctionCall("check_interface", server.Capture.Interface)})
	}

	for _, network := range server.Capture.Networks {
		checks = append(checks, pendingCheck{"network " + network, remote.FunctionCall("check_network", network)})
	}

	if server.Capture.Oracle {
		checks = append(checks, pendingCheck{"bpftrace (oracle)", "check_bpftrace"})
	}

	if server.Capture.Native {
		checks = append(checks,
			pendingCheck{"tcpdump", "check_tcpdump"},
			pendingCheck{"systemd-run", "check_systemd_run"},
		)
	} else {
		checks = append(checks,
			pendingCheck{"docker", "check_docker"},
			pendingCheck{"internet (image build)", "check_internet"},
			pendingCheck{"duckdb", "duckdb_version"},
			pendingCheck{"sensor image", "check_sensor_image"},
		)
	}

	if server.Capture.Interface != "" || len(server.Capture.Networks) > 0 {
		checks = append(checks, pendingCheck{"sensor", "capture_status"})
	}

	return checks
}
