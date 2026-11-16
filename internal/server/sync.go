package server

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/run"
)

// cached is what a sync copies from each run: enough to evaluate and show
// it, nothing raw.
var cached = []string{run.MetaFile, run.RecordingMarker, run.SSL, run.Labelled,
	run.JA4Verify, run.Coverage, run.CaptureLoss,
	run.PerHostDay, run.Gaps, run.Provenance}

// Sync processes new pcaps and copies each run's meta.json and derived
// tables into the local cache. A capture host with a processing server first
// has its completed pcaps sealed and copied there.
func Sync(cfg *Config, s *Server, progress io.Writer) error {
	if err := s.requireSSH("sync"); err != nil {
		return err
	}
	where, err := cfg.processor(s)
	if err != nil {
		return err
	}
	if where != s {
		if err := relay(s, where, progress); err != nil {
			return err
		}
	}
	return processAndCache(where, s.DataDir(), progress)
}

// processAndCache processes on s and caches its runs' tables in dir.
func processAndCache(s *Server, dir string, progress io.Writer) error {
	fmt.Fprintln(progress, "processing on", s.Name)
	if err := processRemote(s); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := removeRecordingMarkers(dir); err != nil {
		return err
	}
	files, err := copyCached(s, dir)
	if err != nil {
		return err
	}
	if err := writePcapCounts(s, dir); err != nil {
		return err
	}
	fmt.Fprintf(progress, "synced %d files into %s\n", files, dir)
	return nil
}

// processRemote processes every run on s. A run without pcaps or records (an
// aborted start) has nothing to process; any other failure is reported, not
// swallowed.
func processRemote(s *Server) error {
	if out, err := s.Run("cd " + ShellQuote(s.Runs) + ` && failed=0; for d in ` + run.DirPattern + `/; do
			[ -n "$(find "$d/` + run.Raw + `" \( -name '*.pcap' -o -name '*.log.gz' \) 2>/dev/null | head -1)" ] || continue
			` + s.sudo(remoteBinary+` process "$PWD/$d"`) + ` >/dev/null 2>/tmp/tlsinv-process.err || { failed=1; echo "${d%/}: $(tail -1 /tmp/tlsinv-process.err)"; }
		done; exit $failed`); err != nil {
		return fmt.Errorf("processing on %s failed: %s", s.Name, strings.TrimSpace(out))
	}
	return nil
}

// A run that stopped recording on the server must stop here too; the copy
// brings the marker back to every run still recording.
func removeRecordingMarkers(dir string) error {
	markers, err := filepath.Glob(filepath.Join(dir, "*", run.RecordingMarker))
	if err != nil {
		return err
	}
	for _, m := range markers {
		if err := os.Remove(m); err != nil {
			return err
		}
	}
	return nil
}

func copyCached(s *Server, dir string) (int, error) {
	var find []string
	for _, f := range cached {
		find = append(find, "-path "+ShellQuote("./*/"+f))
	}
	// One stream of "<size> <path>" lines, each followed by exactly that many
	// bytes. tar would do, but GNU tar fails with ENOSYS on some files under
	// newer kernels where stat and cat do not.
	script := "cd " + ShellQuote(s.Runs) + " && files=$(find . -mindepth 2 -maxdepth 3 \\( " + strings.Join(find, " -o ") +
		` \) -type f) && printf '%s\n' "$files" | while read -r f; do [ -n "$f" ] || continue; echo "$(stat -c %s "$f") $f"; cat "$f"; done`
	files := 0
	err := s.stream(script, func(r io.Reader) error {
		br := bufio.NewReader(r)
		for {
			header, err := br.ReadString('\n')
			if errors.Is(err, io.EOF) && header == "" {
				return nil
			}
			if err != nil {
				return err
			}
			if err := receiveFile(s, dir, header, br); err != nil {
				return err
			}
			files++
		}
	})
	return files, err
}

func receiveFile(s *Server, dir, header string, br *bufio.Reader) error {
	sizeText, name, ok := strings.Cut(strings.TrimSpace(header), " ")
	size, convErr := strconv.ParseInt(sizeText, 10, 64)
	if !ok || convErr != nil {
		return fmt.Errorf("sync from %s: bad header %q", s.Name, header)
	}
	target := filepath.Join(dir, filepath.Clean(name))
	if !strings.HasPrefix(target, dir+string(filepath.Separator)) {
		return fmt.Errorf("refusing %s from %s: outside the cache", name, s.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.Create(target + ".tmp")
	if err != nil {
		return err
	}
	if _, err := io.CopyN(f, br, size); err != nil {
		f.Close()
		return fmt.Errorf("sync from %s: %s: %w", s.Name, name, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(target+".tmp", target)
}

func writePcapCounts(s *Server, dir string) error {
	counts, err := s.Run("cd " + ShellQuote(s.Runs) + " && for d in " + run.DirPattern + "/; do echo \"${d%/} $(find \"$d/" + run.Raw + "\" -name '*.pcap' 2>/dev/null | wc -l)\"; done")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(counts), "\n") {
		if id, n, ok := strings.Cut(line, " "); ok {
			if err := os.WriteFile(filepath.Join(dir, id, PcapCountFile), []byte(strings.TrimSpace(n)), 0o644); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// PcapCountFile holds, in the cache, how many pcaps the run has on the
// server, since the pcaps themselves are not copied.
const PcapCountFile = ".pcaps"
