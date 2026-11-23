package run

import (
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
)

// Code identifies the tlsinv build that produced a run.
type Code struct {
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
}

// Header starts the meta.json of every run.
type Header struct {
	ID      string `json:"id"`
	Profile string `json:"profile"`
	Started string `json:"started"`
	Code    Code   `json:"tlsinv"`
}

// WriteMeta writes meta as the run's meta.json.
func (run Run) WriteMeta(meta any) error {
	return WriteJSON(run.Path(MetaFile), meta)
}

// ReadMeta decodes the run's meta.json into into.
func (run Run) ReadMeta(into any) error {
	meta, err := os.ReadFile(run.Path(MetaFile))
	if err != nil {
		return err
	}

	return json.Unmarshal(meta, into)
}

// WriteJSON writes value as indented JSON with a final newline to filePath.
func WriteJSON(filePath string, value any) error {
	indented, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filePath, append(indented, '\n'), 0o644)
}

// CurrentCode reads the VCS stamp of a binary built with `go build` inside the repository;
// without it the binary cannot vouch for the code that produced a run.
func CurrentCode() (Code, error) {
	buildInfo, ok := debug.ReadBuildInfo()
	if !ok {
		return Code{}, errors.New("binary carries no build info")
	}

	var code Code
	for _, setting := range buildInfo.Settings {
		switch setting.Key {
		case "vcs.revision":
			code.Commit = setting.Value
		case "vcs.modified":
			code.Dirty = setting.Value == "true"
		}
	}

	if code.Commit == "" {
		return Code{}, errors.New("binary carries no VCS stamp; build it with 'go build' inside the repository, not 'go run'")
	}

	return code, nil
}
