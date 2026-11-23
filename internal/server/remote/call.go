package remote

import (
	"os/exec"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/ssh"
)

// Call runs one function of remote.sh on the server.
func Call(server *model.Server, function string, arguments ...string) (string, error) {
	return Run(server, Script(server, FunctionCall(function, arguments...)))
}

// Command is the ssh command that runs one function of remote.sh.
func Command(server *model.Server, function string, arguments ...string) *exec.Cmd {
	return ssh.Command(server.Connection.Target, Script(server, FunctionCall(function, arguments...)))
}
