// Package pipeline is the steps a run goes through after recording, on
// whichever server holds it.
package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/evaluate"
	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/duck"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/run"
)

// Step is one stage of the pipeline a run goes through after recording.
type Step string

const (
	StepProcess   Step = "process"
	StepLabel     Step = "label"
	StepVerify    Step = "verify"
	StepIntegrity Step = "integrity"
)

// Steps is every step in pipeline order.
var Steps = []Step{StepProcess, StepLabel, StepVerify, StepIntegrity}

// RunState says whether a run is still being written, was given up, or is
// complete.
type RunState string

const (
	StateRecording RunState = "recording"
	StateAborted   RunState = "aborted"
	StateSealed    RunState = "sealed"
)

// RunInfo is a run as a front end shows it: its state and which steps
// produced output.
type RunInfo struct {
	run.Run
	Pcaps   int
	State   RunState
	Aborted string
	Done    map[Step]bool
}

// stepResults holds, per step, the file it leaves behind, whose presence
// marks the step done, and the query that summarises what it found.
var stepResults = map[Step]struct{ output, summary string }{
	StepProcess: {run.SSL, `SELECT count(*) || ' handshakes' FROM '` + run.SSL + `'`},
	StepLabel: {run.Labelled, `SELECT (SELECT count(DISTINCT uid) FROM '` + run.Labelled + `') || ' of ' ||
			(SELECT count(*) FROM '` + run.SSL + `') || ' handshakes labelled'`},
	StepVerify: {run.JA4Verify, `SELECT string_agg(n || ' ' || verdict, ' · ' ORDER BY n DESC)
			FROM (SELECT verdict, count(*) AS n FROM '` + run.JA4Verify + `' GROUP BY verdict)`},
	StepIntegrity: {run.PerHostDay, `SELECT (SELECT count(*) FROM '` + run.PerHostDay + `' WHERE ja4_records = 0) || ' host-days without JA4 · ' ||
			(SELECT count(*) FROM '` + run.Gaps + `') || ' gaps'`},
}

// Runs lists the server's runs, newest first.
func Runs(s *server.Server) ([]RunInfo, error) {
	runs, err := run.ListIn(s.DataDir())
	if err != nil {
		return nil, err
	}
	infos := make([]RunInfo, 0, len(runs))
	for i := len(runs) - 1; i >= 0; i-- {
		r := runs[i]
		pcaps, err := pcapCount(s, r)
		if err != nil {
			return nil, err
		}
		done := map[Step]bool{}
		for step, result := range stepResults {
			_, err := os.Stat(r.Path(result.output))
			done[step] = err == nil
		}
		var meta struct {
			Aborted string `json:"aborted"`
		}
		if err := r.ReadMeta(&meta); err != nil {
			return nil, err
		}
		state := StateSealed
		switch {
		case r.Recording():
			state = StateRecording
		case meta.Aborted != "":
			state = StateAborted
		}
		infos = append(infos, RunInfo{Run: r, Pcaps: pcaps, State: state, Aborted: meta.Aborted, Done: done})
	}
	return infos, nil
}

// RunStep runs one pipeline step and returns what it printed. A site run
// knows no machines, so integrity expects the hosts named for the server.
func RunStep(cfg *server.Config, s *server.Server, r run.Run, step Step) (string, error) {
	var expected []string
	if r.Profile() == run.ProfileSite && step == StepIntegrity {
		for ip := range s.Hosts {
			expected = append(expected, ip)
		}
		if len(expected) == 0 {
			return "", fmt.Errorf("name the hosts of %s first; integrity needs to know which hosts to expect", s.Name)
		}
	}
	if s.Connection.Type == server.ConnectionSSH {
		return server.RemoteStep(cfg, s, r.ID(), string(step), expected...)
	}
	var out bytes.Buffer
	err := RunLocal(r, step, expected, &out)
	return out.String(), err
}

// RunLocal runs one pipeline step on a run on this machine.
func RunLocal(r run.Run, step Step, expected []string, out io.Writer) error {
	switch step {
	case StepProcess:
		return ingest.Process(r, out)
	case StepLabel:
		return evaluate.Label(r, out)
	case StepVerify:
		return evaluate.Verify(r, out)
	case StepIntegrity:
		return evaluate.Check(r, expected, out)
	default:
		return fmt.Errorf("unknown step %q", step)
	}
}

// Summary is one line on what a finished step found, for a status bar.
func Summary(r run.Run, step Step) (string, error) {
	result, ok := stepResults[step]
	if !ok {
		return "", fmt.Errorf("unknown step %q", step)
	}
	return duck.Scalar(r.Dir, result.summary)
}

// pcapCount is the run's pcaps, counted on disk for a local server and taken
// from the last sync for an ssh server, whose pcaps stay where they are.
func pcapCount(s *server.Server, r run.Run) (int, error) {
	if s.Connection.Type == server.ConnectionLocal {
		pcaps, err := r.Pcaps()
		return len(pcaps), err
	}
	data, err := os.ReadFile(r.Path(server.PcapCountFile))
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

// Refresh brings a server's processed data up to date: an ssh server syncs,
// a local one processes the runs still recording.
func Refresh(cfg *server.Config, s *server.Server, progress io.Writer) error {
	if s.Connection.Type == server.ConnectionSSH {
		return server.Sync(cfg, s, progress)
	}
	runs, err := Runs(s)
	if err != nil {
		return err
	}
	for _, ri := range runs {
		if ri.State != StateRecording {
			continue
		}
		out, err := RunStep(cfg, s, ri.Run, StepProcess)
		fmt.Fprint(progress, out)
		if errors.Is(err, ingest.ErrNothingCompleted) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", ri.ID(), err)
		}
	}
	return nil
}
