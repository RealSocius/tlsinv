package ingest

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/run"
)

var (
	//go:embed sql/records.sql
	recordsMacro string

	//go:embed sql/pcap_ssl.sql
	pcapSSLQuery string

	//go:embed sql/capture_loss.sql
	captureLossQuery string

	//go:embed sql/http.sql
	httpQuery string

	//go:embed sql/handshakes_from_records.sql
	handshakesFromRecords string

	//go:embed sql/handshakes_from_pcaps.sql
	handshakesFromPcaps string

	//go:embed sql/ssl.sql
	sslQuery string

	//go:embed sql/handshake_count.sql
	handshakeCountQuery string
)

// writeTables rewrites every derived table of a run.
//
// Tables:
//   - pcap_ssl.parquet: Zeek over the pcaps, when there are pcaps.
//   - ssl.parquet: the ssl records, or pcap_ssl.parquet for a run without
//     records.
//   - capture_loss.parquet, http.parquet: when the records hold the stream.
func writeTables(recording run.Run, pcaps, records []string) error {
	if len(pcaps) > 0 {
		if err := duckdb.Exec(recording.Directory, pcapSSLQuery); err != nil {
			return err
		}
	}

	recordCountByStream := countRecordsByStream(records)
	handshakes := handshakesFromPcaps
	if len(records) > 0 {
		if recordCountByStream[run.StreamSSL] == 0 {
			return fmt.Errorf("%s: the records hold no TLS handshake yet", recording.Directory)
		}

		handshakes = recordsMacro + handshakesFromRecords
	}

	if err := writeStreamTables(recording, recordCountByStream); err != nil {
		return err
	}

	return duckdb.Exec(recording.Directory, handshakes+sslQuery)
}

// countRecordsByStream counts the record files of each Zeek stream, named <stream>.<stamp>.log.gz.
func countRecordsByStream(records []string) map[string]int {
	recordCountByStream := map[string]int{}
	for _, record := range records {
		stream, _, _ := strings.Cut(filepath.Base(record), ".")
		recordCountByStream[stream]++
	}

	return recordCountByStream
}

// writeStreamTables writes capture_loss.parquet and http.parquet for the streams the records hold.
func writeStreamTables(recording run.Run, recordCountByStream map[string]int) error {
	if recordCountByStream[run.StreamCaptureLoss] > 0 {
		if err := duckdb.Exec(recording.Directory, recordsMacro+captureLossQuery); err != nil {
			return err
		}
	}

	if recordCountByStream[run.StreamHTTP] > 0 {
		return duckdb.Exec(recording.Directory, recordsMacro+httpQuery)
	}

	return nil
}
