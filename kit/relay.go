package kit

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/RealSocius/tlsinv/run"
)

// relay brings a capture host's sealed files to the server that processes
// them. It seals what the capture host has finished, copies whatever the
// processing server lacks through this machine without storing it, and has
// the processing server verify every copy against the checksums written on
// the capture host. Raw data thus stays on company hosts.
func relay(capture, processing *Server, progress io.Writer) error {
	fmt.Fprintln(progress, "sealing completed pcaps on", capture.Name)
	if out, err := capture.conn().run("cd " + shellQuote(capture.Runs) + ` && for d in ` + run.DirPattern + `; do [ -d "$d/` + run.Raw + `" ] || continue; ` +
		capture.sudo(remoteBinary+` run seal-completed "$PWD/$d"`) + ` >/dev/null || exit 1; done; true`); err != nil {
		return fmt.Errorf("sealing on %s: %w %s", capture.Name, err, out)
	}

	sources, err := sealedFiles(capture)
	if err != nil {
		return err
	}
	present, err := presentOn(processing)
	if err != nil {
		return err
	}
	copied := 0
	for runID, rf := range sources {
		dst := path.Join(processing.Runs, runID)
		// meta.json and SHA256SUMS change while a run records, the marker
		// says whether it still does; they are copied every time.
		for _, f := range []string{run.MetaFile, run.Checksums} {
			if err := copyBetween(capture, path.Join(capture.Runs, runID, f), processing, path.Join(dst, f)); err != nil {
				return err
			}
		}
		marker := "sudo -n rm -f " + shellQuote(path.Join(dst, run.RecordingMarker))
		if rf.recording {
			marker = "sudo -n touch " + shellQuote(path.Join(dst, run.RecordingMarker))
		}
		if _, err := processing.conn().run(marker); err != nil {
			return err
		}
		for _, f := range rf.files {
			if f == run.MetaFile || present[runID+"/"+f] {
				continue
			}
			if err := copyBetween(capture, path.Join(capture.Runs, runID, f), processing, path.Join(dst, f)); err != nil {
				return err
			}
			copied++
		}
		if out, err := processing.conn().run("cd " + shellQuote(dst) + " && sudo -n sha256sum -c --quiet " + run.Checksums); err != nil {
			return fmt.Errorf("copies of %s on %s do not match their checksums: %w %s", runID, processing.Name, err, out)
		}
	}
	fmt.Fprintf(progress, "copied %d files from %s to %s, all checksums match\n", copied, capture.Name, processing.Name)
	return nil
}

type runFiles struct {
	recording bool
	files     []string
}

// sealedFiles lists, per run on the capture host, the files its SHA256SUMS
// covers and whether it is still recording.
func sealedFiles(s *Server) (map[string]*runFiles, error) {
	out, err := s.conn().run("cd " + shellQuote(s.Runs) + ` && for d in ` + run.DirPattern + `; do [ -f "$d/` + run.Checksums + `" ] || continue
		if [ -f "$d/` + run.RecordingMarker + `" ]; then echo "RUN $d recording"; else echo "RUN $d done"; fi
		awk '{print "FILE " $2}' "$d/` + run.Checksums + `"; done; true`)
	if err != nil {
		return nil, err
	}
	runs := map[string]*runFiles{}
	var current *runFiles
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		kind, rest, _ := strings.Cut(line, " ")
		switch kind {
		case "RUN":
			id, state, _ := strings.Cut(rest, " ")
			current = &runFiles{recording: state == "recording"}
			runs[id] = current
		case "FILE":
			if current != nil {
				current.files = append(current.files, rest)
			}
		}
	}
	return runs, nil
}

// presentOn lists the files already on the processing server, as run/path.
func presentOn(processing *Server) (map[string]bool, error) {
	out, err := processing.conn().run("sudo -n mkdir -p " + shellQuote(processing.Runs) + " && cd " + shellQuote(processing.Runs) +
		" && find . -mindepth 2 -type f | sed 's|^\\./||'")
	if err != nil {
		return nil, err
	}
	present := map[string]bool{}
	for _, f := range strings.Split(strings.TrimSpace(out), "\n") {
		if f != "" {
			present[f] = true
		}
	}
	return present, nil
}

// copyBetween streams a file from one server to another through this
// machine, written to a temporary name and renamed once complete.
func copyBetween(from *Server, src string, to *Server, dst string) error {
	read := sshCommand(from.Connection.Target, "sudo -n cat "+shellQuote(src))
	write := sshCommand(to.Connection.Target,
		"sudo -n mkdir -p "+shellQuote(path.Dir(dst))+" && sudo -n tee "+shellQuote(dst+".tmp")+" >/dev/null && sudo -n chmod 444 "+shellQuote(dst+".tmp")+
			" && sudo -n mv -f "+shellQuote(dst+".tmp")+" "+shellQuote(dst))
	pr, pw := io.Pipe()
	read.Stdout, write.Stdin = pw, pr
	var readErr, writeErr bytes.Buffer
	read.Stderr, write.Stderr = &readErr, &writeErr
	if err := write.Start(); err != nil {
		return err
	}
	if err := read.Run(); err != nil {
		pw.CloseWithError(err)
		write.Wait()
		return fmt.Errorf("reading %s on %s: %w: %s", src, from.Name, err, strings.TrimSpace(readErr.String()))
	}
	pw.Close()
	if err := write.Wait(); err != nil {
		return fmt.Errorf("writing %s on %s: %w: %s", dst, to.Name, err, strings.TrimSpace(writeErr.String()))
	}
	return nil
}
