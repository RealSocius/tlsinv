// Package live follows the live logs of the runs a server is recording.
package live

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/run"
)

// Reader remembers how far it has read each live log.
type Reader struct {
	server  *server.Server
	offsets map[string]int64
}

func NewReader(s server.Server) *Reader {
	return &Reader{server: &s, offsets: map[string]int64{}}
}

// liveLog is one live ssl.log of a recording run, relative to Server.Runs.
type liveLog struct {
	path string
	size int64
}

// Poll returns the handshakes written since the last call, from every run of
// the server that is still recording.
func (lr *Reader) Poll() ([]topology.LiveEvent, error) {
	logs, err := lr.list()
	if err != nil {
		return nil, err
	}
	known, err := store.KnownHosts(lr.server)
	if err != nil {
		return nil, err
	}
	offsets := maps.Clone(lr.offsets)
	var events []topology.LiveEvent
	for _, l := range logs {
		if l.size < offsets[l.path] {
			offsets[l.path] = 0
		}
		if l.size == offsets[l.path] {
			continue
		}
		data, err := lr.read(l.path, offsets[l.path], l.size)
		if err != nil {
			return nil, err
		}
		parsed, consumed, err := parseLive(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l.path, err)
		}
		offsets[l.path] += consumed
		for _, e := range parsed {
			e.Server = lr.server.Name
			e.FromName, e.ToName = store.NameOf(lr.server, known, e.From), store.NameOf(lr.server, known, e.To)
			events = append(events, e)
		}
	}
	lr.offsets = offsets
	return events, nil
}

// list finds the live logs of recording runs: <run>/live/ssl.log for a site
// run, <run>/live/<sensor>/ssl.log for a shared one.
func (lr *Reader) list() ([]liveLog, error) {
	s := lr.server
	if s.Connection.Type == server.ConnectionSSH {
		out, err := s.Run("cd " + server.ShellQuote(s.Runs) + ` && for d in ` + run.DirPattern + `; do [ -f "$d/` + run.RecordingMarker + `" ] || continue
			for f in "$d"/` + run.LiveDir("") + `/ssl.log "$d"/` + run.LiveDir("*") + `/ssl.log; do [ -f "$f" ] && echo "$f $(stat -c %s "$f")"; done; done; true`)
		if err != nil {
			return nil, err
		}
		var logs []liveLog
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			path, size, ok := strings.Cut(line, " ")
			if !ok {
				continue
			}
			n, err := strconv.ParseInt(size, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: listing live logs: %q", s.Name, line)
			}
			logs = append(logs, liveLog{path, n})
		}
		return logs, nil
	}
	var logs []liveLog
	for _, pattern := range []string{"*/" + run.LiveDir("") + "/ssl.log", "*/" + run.LiveDir("*") + "/ssl.log"} {
		matches, err := filepath.Glob(filepath.Join(s.Runs, pattern))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			rel, err := filepath.Rel(s.Runs, m)
			if err != nil {
				return nil, err
			}
			if !(run.Run{Dir: filepath.Join(s.Runs, strings.Split(rel, string(filepath.Separator))[0])}).Recording() {
				continue
			}
			info, err := os.Stat(m)
			if err != nil {
				return nil, err
			}
			logs = append(logs, liveLog{filepath.ToSlash(rel), info.Size()})
		}
	}
	return logs, nil
}

// read returns the bytes of a live log from offset up to size.
func (lr *Reader) read(path string, offset, size int64) ([]byte, error) {
	s := lr.server
	if s.Connection.Type == server.ConnectionSSH {
		out, err := s.Run(fmt.Sprintf("tail -c +%d %s | head -c %d", offset+1, server.ShellQuote(filepath.Join(s.Runs, path)), size-offset))
		return []byte(out), err
	}
	f, err := os.Open(filepath.Join(s.Runs, path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, size-offset)
	_, err = f.ReadAt(buf, offset)
	if err == io.EOF {
		err = nil
	}
	return buf, err
}

// parseLive reads Zeek's JSON lines and reports how many bytes it consumed:
// a trailing line without newline is still being written and stays unread.
func parseLive(data []byte) ([]topology.LiveEvent, int64, error) {
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return nil, 0, nil
	}
	var events []topology.LiveEvent
	for _, line := range bytes.Split(data[:end], []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec struct {
			TS       float64 `json:"ts"`
			From     string  `json:"id.orig_h"`
			FromPort int     `json:"id.orig_p"`
			To       string  `json:"id.resp_h"`
			Port     int     `json:"id.resp_p"`
			SNI      string  `json:"server_name"`
			JA4      string  `json:"ja4"`
		}
		if err := json.Unmarshal(line, &rec); err != nil {
			return nil, 0, err
		}
		if rec.JA4 == "" {
			continue
		}
		sec := int64(rec.TS)
		events = append(events, topology.LiveEvent{
			Time: time.Unix(sec, int64((rec.TS-float64(sec))*1e9)).UTC(), From: rec.From, FromPort: rec.FromPort, To: rec.To,
			Port: rec.Port, SNI: rec.SNI, JA4: rec.JA4, Client: topology.ParseJA4(rec.JA4),
		})
	}
	return events, int64(end + 1), nil
}
