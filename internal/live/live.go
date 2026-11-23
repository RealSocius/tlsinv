// Package live follows the live logs of the runs a server is recording.
package live

import (
	"fmt"
	"maps"

	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
)

// Reader remembers how far it has read each live log.
//
// Fields:
//   - location: where the live logs are.
//   - offsets: bytes consumed per log path, relative to Server.Runs.
type Reader struct {
	server   *server.Server
	location pipeline.Location
	offsets  map[string]int64
}

func NewReader(recordingServer server.Server) *Reader {
	return &Reader{
		server:   &recordingServer,
		location: pipeline.LocationOf(&recordingServer),
		offsets:  map[string]int64{},
	}
}

// Poll returns the handshakes written since the last call, from every run of
// the server that is still recording.
func (reader *Reader) Poll() ([]topology.LiveEvent, error) {
	liveLogs, err := reader.location.LiveLogs()
	if err != nil {
		return nil, err
	}

	known, err := store.KnownHosts(reader.server)
	if err != nil {
		return nil, err
	}

	offsets := maps.Clone(reader.offsets)
	var events []topology.LiveEvent
	for _, liveLog := range liveLogs {
		if liveLog.Size < offsets[liveLog.Path] {
			offsets[liveLog.Path] = 0
		}

		if liveLog.Size == offsets[liveLog.Path] {
			continue
		}

		logEvents, consumed, err := reader.readEvents(liveLog, offsets[liveLog.Path], known)
		if err != nil {
			return nil, err
		}

		offsets[liveLog.Path] += consumed
		events = append(events, logEvents...)
	}

	reader.offsets = offsets

	return events, nil
}

// readEvents reads a live log from offset and names the hosts of its events.
//
// Returns:
//   - the events of the complete lines.
//   - how many bytes those lines took.
func (reader *Reader) readEvents(liveLog pipeline.LiveLog, offset int64, known map[string]string) ([]topology.LiveEvent, int64, error) {
	unread, err := reader.location.ReadLiveLog(liveLog.Path, offset, liveLog.Size)
	if err != nil {
		return nil, 0, err
	}

	events, consumed, err := parseZeekSSLLog(unread)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", liveLog.Path, err)
	}

	for i := range events {
		events[i].Server = reader.server.Name
		events[i].FromName = store.DisplayName(reader.server, known, events[i].From)
		events[i].ToName = store.DisplayName(reader.server, known, events[i].To)
	}

	return events, consumed, nil
}
