package run

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// DerivedName names what is derived from a pcap.
//
// Names:
//   - raw/go-24.pcap: go-24.
//   - raw/pcap/<hour>.pcap: <hour>.
//   - raw/pcap/<sensor>/<hour>.pcap: <sensor>_<hour>.
func DerivedName(pcap string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(pcap, Raw+"/"), "pcap/"), ".pcap")

	return strings.ReplaceAll(name, "/", "_")
}

// RequireDerived fails when the run is not processed yet.
func (run Run) RequireDerived() error {
	if _, err := os.Stat(run.Path(SSL)); err != nil {
		return fmt.Errorf("%s: no "+SSL+", run 'tlsinv process' first", run.Directory)
	}

	return nil
}

// MoveDerivedAside renames derived/ to derived.replaced-<UTC>/, so a rebuild
// starts empty and the tables it replaces stay available for comparison.
func (run Run) MoveDerivedAside() (string, error) {
	replacedDirectory := run.Path(Derived + ".replaced-" + time.Now().UTC().Format(StampLayout))

	return replacedDirectory, os.Rename(run.Path(Derived), replacedDirectory)
}
