// Package systemd runs transient units: restarted after a crash, gone once
// stopped.
package systemd

import "github.com/RealSocius/tlsinv/internal/tool/shell"

func Active(unit string) bool {
	activeState, err := shell.Line("", "systemctl", "is-active", unit)
	return err == nil && activeState == "active"
}

// Run starts a transient unit; args are systemd-run's.
func Run(arguments ...string) error {
	_, err := shell.Out("", nil, "systemd-run", arguments...)
	return err
}

// Stop stops those of units that are active.
func Stop(units ...string) error {
	for _, unit := range units {
		if !Active(unit) {
			continue
		}

		if err := StopUnit(unit); err != nil {
			return err
		}
	}

	return nil
}

func StopUnit(unit string) error {
	_, err := shell.Out("", nil, "systemctl", "stop", unit)
	return err
}

// Show returns properties of unit, such as ActiveState.
func Show(unit string, properties string) (string, error) {
	return shell.Line("", "systemctl", "show", unit, "--property="+properties)
}
