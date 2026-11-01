package kit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/run"
)

// LiveEvent is one handshake from a sensor's live Zeek, seconds after it
// happened. It is for watching, not for evaluation: only the pcaps are sealed.
type LiveEvent struct {
	Time     time.Time   `json:"time"`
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

// Poll returns the handshakes written since the last call, from every run of
// the server that is still recording.
func (lr *LiveReader) Poll() ([]LiveEvent, error) {
	if lr.server.Connection.Type != "local" {
		return nil, fmt.Errorf("%s: live over %s connections is not built yet", lr.server.Name, lr.server.Connection.Type)
	}
	logs, err := filepath.Glob(filepath.Join(lr.server.Runs, "*", "live", "ssl.log"))
	if err != nil {
		return nil, err
	}
	shared, err := filepath.Glob(filepath.Join(lr.server.Runs, "*", "live", "*", "ssl.log"))
	if err != nil {
		return nil, err
	}
	names, err := machineNames(lr.server)
	if err != nil {
		return nil, err
	}
	name := func(addr string) string {
		if n := lr.server.HostName(addr); n != addr {
			return n
		}
		if n, ok := names[addr]; ok {
			return n
		}
		return addr
	}
	var events []LiveEvent
	for _, path := range append(logs, shared...) {
		runDir := strings.SplitN(strings.TrimPrefix(path, lr.server.Runs+string(filepath.Separator)), string(filepath.Separator), 2)[0]
		r := run.Run{Dir: filepath.Join(lr.server.Runs, runDir)}
		if !r.Recording() {
			continue
		}
		sensor := filepath.Base(filepath.Dir(path))
		if sensor == "live" {
			sensor = ""
		}
		read, err := lr.read(path)
		if err != nil {
			return nil, err
		}
		for _, e := range read {
			e.Run, e.Sensor = r.ID(), sensor
			e.FromName, e.ToName = name(e.From), name(e.To)
			events = append(events, e)
		}
	}
	return events, nil
}

// read returns the complete lines added since the last read. A file that
// shrank was rewritten by a restarted sensor and is read from the start.
func (lr *LiveReader) read(path string) ([]LiveEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < lr.offsets[path] {
		lr.offsets[path] = 0
	}
	if _, err := f.Seek(lr.offsets[path], io.SeekStart); err != nil {
		return nil, err
	}
	var events []LiveEvent
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		lr.offsets[path] += int64(len(line))
		var rec struct {
			TS       float64 `json:"ts"`
			From     string  `json:"id.orig_h"`
			FromPort int     `json:"id.orig_p"`
			To       string  `json:"id.resp_h"`
			Port     int     `json:"id.resp_p"`
			SNI      string  `json:"server_name"`
			JA4      string  `json:"ja4"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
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
	return events, nil
}
