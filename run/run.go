// Package run is the only code that knows the layout of a run on disk,
// runs/<UTC start>-<profile>/ with meta.json, raw/, SHA256SUMS and derived/.
package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Run is one run directory.
type Run struct{ Directory string }

// AbsoluteRoot is the runs directory, $TLSINV_RUNS or ./runs, made absolute.
func AbsoluteRoot() string {
	directory, err := filepath.Abs(runsRoot())
	if err != nil {
		return runsRoot()
	}

	return directory
}

// New creates a run of profile starting now.
func New(profile string) (Run, error) { return newStartingAt(profile, time.Now()) }

// Create creates a run of profile and the header of its meta.json.
func Create(profile string) (Run, Header, error) {
	code, err := CurrentCode()
	if err != nil {
		return Run{}, Header{}, err
	}

	run, err := New(profile)
	if err != nil {
		return run, Header{}, err
	}

	return run, Header{ID: run.ID(), Profile: profile, Started: time.Now().UTC().Format(time.RFC3339), Code: code}, nil
}

// Resolve accepts a run directory, a unique prefix of a run id, or "latest".
func Resolve(reference string) (Run, error) {
	if reference == "" {
		return Run{}, errors.New("a run id or directory is required")
	}

	if reference == "latest" {
		runs, err := List()
		if err != nil {
			return Run{}, err
		}

		if len(runs) == 0 {
			return Run{}, fmt.Errorf("no runs in %s (set TLSINV_RUNS to the runs directory)", AbsoluteRoot())
		}

		return runs[len(runs)-1], nil
	}

	if fileInfo, err := os.Stat(reference); err == nil && fileInfo.IsDir() {
		return fromDirectory(reference)
	}

	matches, _ := filepath.Glob(filepath.Join(runsRoot(), reference+"*"))
	switch len(matches) {
	case 0:
		return Run{}, fmt.Errorf("no run matches %q in %s (set TLSINV_RUNS to the runs directory)", reference, AbsoluteRoot())
	case 1:
		return fromDirectory(matches[0])
	default:
		return Run{}, fmt.Errorf("%q matches several runs: %s", reference, strings.Join(matches, ", "))
	}
}

// List lists the runs in the runs directory, oldest first.
func List() ([]Run, error) { return ListIn(runsRoot()) }

// ListIn lists the runs in directory, oldest first.
func ListIn(directory string) ([]Run, error) {
	matches, err := filepath.Glob(filepath.Join(directory, RunDirectoryPattern))
	if err != nil {
		return nil, err
	}

	slices.Sort(matches)
	runs := make([]Run, 0, len(matches))
	for _, match := range matches {
		if fileInfo, err := os.Stat(match); err == nil && fileInfo.IsDir() {
			runs = append(runs, Run{match})
		}
	}

	return runs, nil
}

// ID is the run's UTC start.
func (run Run) ID() string { return run.nameParts()[0] }

// Profile is what recorded the run.
func (run Run) Profile() string { return run.nameParts()[1] }

// Path joins elements onto the run directory.
func (run Run) Path(elements ...string) string {
	return filepath.Join(append([]string{run.Directory}, elements...)...)
}

// nameParts splits the directory name <id>-<profile> at its first dash.
func (run Run) nameParts() []string { return strings.SplitN(filepath.Base(run.Directory), "-", 2) }

// runsRoot is $TLSINV_RUNS, else runs.
func runsRoot() string {
	if directory := os.Getenv("TLSINV_RUNS"); directory != "" {
		return directory
	}

	return "runs"
}

// newStartingAt creates the directory of a run of profile that starts at start.
func newStartingAt(profile string, start time.Time) (Run, error) {
	directory, err := filepath.Abs(filepath.Join(runsRoot(), start.UTC().Format(StampLayout)+"-"+profile))
	if err != nil {
		return Run{}, err
	}

	if err := checkRunName(directory); err != nil {
		return Run{}, err
	}

	if _, err := os.Stat(directory); err == nil {
		return Run{}, fmt.Errorf("%s exists already", directory)
	}

	return Run{directory}, os.MkdirAll(filepath.Join(directory, Raw), 0o755)
}

// fromDirectory is the run in runPath, which must be named like a run.
func fromDirectory(runPath string) (Run, error) {
	directory, err := filepath.Abs(runPath)
	if err != nil {
		return Run{}, err
	}

	return Run{directory}, checkRunName(directory)
}

// checkRunName fails unless directory is named <id>-<profile>.
func checkRunName(directory string) error {
	if id, profile, _ := strings.Cut(filepath.Base(directory), "-"); id == "" || profile == "" {
		return fmt.Errorf("%s is not a run: its name must be <id>-<profile>", directory)
	}

	return nil
}
