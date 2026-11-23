package deploy

import (
	"fmt"
	"os"
	"path/filepath"
)

func LinuxBinary() (string, error) {
	if path := os.Getenv("TLSINV_LINUX"); path != "" {
		return path, nil
	}

	self, err := os.Executable()
	if err != nil {
		return "", err
	}

	path := filepath.Join(filepath.Dir(self), "tlsinv-linux-amd64")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no linux binary at %s; build it: GOOS=linux GOARCH=amd64 go build -o %s ./cmd/tlsinv", path, path)
	}

	return path, nil
}
