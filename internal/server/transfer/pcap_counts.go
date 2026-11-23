package transfer

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

const PcapCountFile = ".pcaps"

// writePcapCounts writes each run's pcap count on processing into its
// PcapCountFile; a run not in the cache is skipped.
func writePcapCounts(processing *model.Server, cache string) error {
	counts, err := remote.Call(processing, "pcap_counts")
	if err != nil {
		return err
	}

	for _, countLine := range remote.OutputLines(counts) {
		id, count, ok := strings.Cut(countLine, " ")
		if !ok {
			continue
		}

		err := os.WriteFile(filepath.Join(cache, id, PcapCountFile), []byte(strings.TrimSpace(count)), 0o644)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}
