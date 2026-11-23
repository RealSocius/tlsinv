// Package ssh builds the ssh commands tlsinv runs on a server.
package ssh

import (
	"os/exec"

	"github.com/RealSocius/tlsinv/internal/tool/shell"
)

// Command runs script under sh, not the remote login shell: zsh would not
// expand the run pattern remote.sh receives as a variable.
func Command(target, script string, options ...string) *exec.Cmd {
	remoteCommand := "sh -c " + shell.Quote(script)
	return exec.Command("ssh", append(append([]string{"-o", "BatchMode=yes"}, options...), target, remoteCommand)...)
}
