package kit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/run"
)

// LiveEvent is one handshake from a sensor's live Zeek, seconds after it
// happened. It is for watching, not for evaluation: only the pcaps are sealed.
type LiveEvent struct {
	Time     time.Time   `json:"time"`
	Server   string      `json:"server"`
	Run      string      `json:"run"`
	Sensor   string      `json:"sensor"`
	From     string      `json:"from"`
	FromPort int         `json:"from_port"`
	FromName string      `json:"from_name"`
	To       string      `json:"to"`
	ToName   string      `json:"to_name"`
	Port     int         `json:"port"`
	SNI      string      `json:"sni"`
	JA4      string      `json:"ja4"`
	Client   Fingerprint `json:"client"`
}

// LiveReader remembers how far it has read each live log.
type LiveReader struct {
	server  *Server
	offsets map[string]int64
}

func NewLiveReader(s *Server) *LiveReader {
	return &LiveReader{server: s, offsets: map[string]int64{}}
}

// liveLog is one live ssl.log of a recording run, relative to Server.Runs.
type liveLog struct {
	path string
	size int64
}

// Poll returns the handshakes written since the last call, from every run of
// the server that is still recording.
func (lr *LiveReader) Poll() ([]LiveEvent, error) {
	logs, err := lr.list()
	if err != nil {
		return nil, err
	}
	known, err := knownHosts(lr.server)
	if err != nil {
		return nil, err
	}
	var events []LiveEvent
	for _, l := range logs {
		if l.size < lr.offsets[l.path] {
			lr.offsets[l.path] = 0
		}
		if l.size == lr.offsets[l.path] {
			continue
		}
		data, err := lr.read(l.path, lr.offsets[l.path], l.size)
		if err != nil {
			return nil, err
		}
		parsed, consumed, err := parseLive(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l.path, err)
		}
		lr.offsets[l.path] += consumed
		parts := strings.Split(l.path, "/")
		runID, sensor := strings.SplitN(parts[0], "-", 2)[0], ""
		if len(parts) == 4 {
			sensor = parts[2]
		}
		for _, e := range parsed {
			e.Server, e.Run, e.Sensor = lr.server.Name, runID, sensor
			e.FromName, e.ToName = nameOf(lr.server, known, e.From), nameOf(lr.server, known, e.To)
			events = append(events, e)
		}
	}
	return events, nil
}

// list finds the live logs of recording runs: <run>/live/ssl.log for a site
// run, <run>/live/<sensor>/ssl.log for a shared one.
func (lr *LiveReader) list() ([]liveLog, error) {
	s := lr.server
	if s.Connection.Type == "ssh" {
		out, err := s.conn().run("cd " + shellQuote(s.Runs) + ` && for d in *-*; do [ -f "$d/RECORDING" ] || continue
			for f in "$d"/live/ssl.log "$d"/live/*/ssl.log; do [ -f "$f" ] && echo "$f $(stat -c %s "$f")"; done; done; true`)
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
	for _, pattern := range []string{"*/live/ssl.log", "*/live/*/ssl.log"} {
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
func (lr *LiveReader) read(path string, offset, size int64) ([]byte, error) {
	s := lr.server
	if s.Connection.Type == "ssh" {
		out, err := s.conn().run(fmt.Sprintf("tail -c +%d %s | head -c %d", offset+1, shellQuote(filepath.Join(s.Runs, path)), size-offset))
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
func parseLive(data []byte) ([]LiveEvent, int64, error) {
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return nil, 0, nil
	}
	var events []LiveEvent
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
		events = append(events, LiveEvent{
			Time: time.Unix(sec, int64((rec.TS-float64(sec))*1e9)).UTC(), From: rec.From, FromPort: rec.FromPort, To: rec.To,
			Port: rec.Port, SNI: rec.SNI, JA4: rec.JA4, Client: ParseJA4(rec.JA4),
		})
	}
	return events, int64(end + 1), nil
}
