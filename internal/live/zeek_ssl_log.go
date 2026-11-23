package live

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/RealSocius/tlsinv/internal/topology"
)

// zeekSSLRecord is the part of one ssl.log line a live event needs.
type zeekSSLRecord struct {
	Timestamp  float64 `json:"ts"`
	From       string  `json:"id.orig_h"`
	FromPort   int     `json:"id.orig_p"`
	To         string  `json:"id.resp_h"`
	ToPort     int     `json:"id.resp_p"`
	ServerName string  `json:"server_name"`
	JA4        string  `json:"ja4"`
}

// parseZeekSSLLog reads Zeek's JSON lines and reports how many bytes it consumed:
// a trailing line without newline is still being written and stays unread.
func parseZeekSSLLog(unread []byte) ([]topology.LiveEvent, int64, error) {
	end := bytes.LastIndexByte(unread, '\n')
	if end < 0 {
		return nil, 0, nil
	}

	var events []topology.LiveEvent
	for _, logLine := range bytes.Split(unread[:end], []byte("\n")) {
		if len(logLine) == 0 {
			continue
		}

		var record zeekSSLRecord
		if err := json.Unmarshal(logLine, &record); err != nil {
			return nil, 0, err
		}

		if record.JA4 == "" {
			continue
		}

		events = append(events, record.event())
	}

	return events, int64(end + 1), nil
}

func (record zeekSSLRecord) event() topology.LiveEvent {
	seconds := int64(record.Timestamp)

	return topology.LiveEvent{
		Time:     time.Unix(seconds, int64((record.Timestamp-float64(seconds))*1e9)).UTC(),
		From:     record.From,
		FromPort: record.FromPort,
		To:       record.To,
		Port:     record.ToPort,
		SNI:      record.ServerName,
		JA4:      record.JA4,
		Client:   topology.ParseJA4(record.JA4),
	}
}
