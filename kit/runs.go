package kit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/evaluate"
	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/sh"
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

// stepOutput is the file a step leaves behind; its presence marks the step done.
var stepOutput = map[Step]string{
	StepProcess:   "derived/ssl.parquet",
	StepLabel:     "derived/labelled.parquet",
	StepVerify:    "derived/ja4_verify.parquet",
	StepIntegrity: "derived/per_host_day.parquet",
}

func Runs(s *Server) ([]RunInfo, error) {
	root, err := filepath.Glob(filepath.Join(s.DataDir(), "*-*"))
	if err != nil {
		return nil, err
	}
	infos := make([]RunInfo, 0, len(root))
	for i := len(root) - 1; i >= 0; i-- {
		if info, err := os.Stat(root[i]); err != nil || !info.IsDir() {
			continue
		}
		r := run.Run{Dir: root[i]}
		pcaps, err := pcapCount(s, r)
		if err != nil {
			return nil, err
		}
		done := map[Step]bool{}
		for step, file := range stepOutput {
			_, err := os.Stat(r.Path(file))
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
func RunStep(cfg *Config, s *Server, r run.Run, step Step) (string, error) {
	var expected []string
	if r.Profile() == "site" && step == StepIntegrity {
		for ip := range s.Hosts {
			expected = append(expected, ip)
		}
		if len(expected) == 0 {
			return "", fmt.Errorf("name the hosts of %s first; integrity needs to know which hosts to expect", s.Name)
		}
	}
	if s.Connection.Type == "ssh" {
		return RemoteStep(cfg, s, r.ID(), step, expected...)
	}
	var out bytes.Buffer
	var err error
	switch step {
	case StepProcess:
		err = ingest.Process(r, &out)
	case StepLabel:
		err = evaluate.Label(r, &out)
	case StepVerify:
		err = evaluate.Verify(r, &out)
	case StepIntegrity:
		err = evaluate.Check(r, expected, &out)
	default:
		err = fmt.Errorf("unknown step %q", step)
	}
	return out.String(), err
}

// Summary is one line on what a finished step found, for a status bar.
func Summary(r run.Run, step Step) (string, error) {
	queries := map[Step]string{
		StepProcess: `SELECT count(*) || ' handshakes' FROM 'derived/ssl.parquet'`,
		StepLabel: `SELECT (SELECT count(DISTINCT uid) FROM 'derived/labelled.parquet') || ' of ' ||
			(SELECT count(*) FROM 'derived/ssl.parquet') || ' handshakes labelled'`,
		StepVerify: `SELECT string_agg(n || ' ' || verdict, ' · ' ORDER BY n DESC)
			FROM (SELECT verdict, count(*) AS n FROM 'derived/ja4_verify.parquet' GROUP BY verdict)`,
		StepIntegrity: `SELECT (SELECT count(*) FROM 'derived/per_host_day.parquet' WHERE ja4_records = 0) || ' host-days without JA4 · ' ||
			(SELECT count(*) FROM 'derived/gaps.parquet') || ' gaps'`,
	}
	q, ok := queries[step]
	if !ok {
		return "", fmt.Errorf("unknown step %q", step)
	}
	return sh.Line(r.Dir, "duckdb", "-noheader", "-list", "-c", q)
}

// pcapCount is the run's pcaps, counted on disk for a local server and taken
// from the last sync for an ssh server, whose pcaps stay where they are.
func pcapCount(s *Server, r run.Run) (int, error) {
	if s.Connection.Type == "local" {
		pcaps, err := r.Pcaps()
		return len(pcaps), err
	}
	data, err := os.ReadFile(r.Path(pcapCountFile))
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
func Refresh(cfg *Config, s *Server, progress io.Writer) error {
	if s.Connection.Type == "ssh" {
		return Sync(cfg, s, progress)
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
