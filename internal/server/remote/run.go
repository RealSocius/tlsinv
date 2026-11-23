package remote

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/ssh"
)

// Run executes a shell script over ssh where the server's runs are.
//
// Returns:
//   - its stdout.
//   - on a non-zero exit, an error carrying its stderr.
//
// Every call goes through ~/.ssh/config, so jump hosts and connection sharing apply.
func Run(server *model.Server, script string) (string, error) {
	command := ssh.Command(server.Connection.Target, script, "-o", "ConnectTimeout=15")

	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return stdout.String(), CommandError(server, err, &stderr)
	}

	return stdout.String(), nil
}

// CommandError is a failed command on the server, with what it wrote to
// stderr.
func CommandError(server *model.Server, err error, stderr *bytes.Buffer) error {
	return fmt.Errorf("%s: %w: %s", server.Name, err, strings.TrimSpace(stderr.String()))
}
