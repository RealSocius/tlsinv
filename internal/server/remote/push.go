package remote

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
)

// Push copies a local file to path on the server, through stdin.
func Push(server *model.Server, local, path string) error {
	file, err := os.Open(local)
	if err != nil {
		return err
	}
	defer file.Close()

	command := Command(server, "receive_file", path)
	command.Stdin = file
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s: copy %s: %w: %s", server.Name, local, err, strings.TrimSpace(stderr.String()))
	}

	return nil
}
