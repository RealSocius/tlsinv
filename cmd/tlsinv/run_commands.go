package main

import (
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/RealSocius/tlsinv/run"
)

// runCommand runs 'tlsinv run open|seal|seal-completed'.
func runCommand(arguments []string) error {
	switch {
	case len(arguments) == 3 && arguments[0] == "open":
		return openRun(arguments[1], arguments[2])
	case len(arguments) == 2 && (arguments[0] == "seal-completed" || arguments[0] == "seal"):
		sealedRun, err := run.Resolve(arguments[1])
		if err != nil {
			return err
		}

		if arguments[0] == "seal-completed" {
			return sealCompletedPcaps(sealedRun)
		}

		return sealRun(sealedRun)
	default:
		return fmt.Errorf("usage: tlsinv run open <profile> <meta.json> | tlsinv run seal <run>")
	}
}

// openRun opens a run several sensors record into and prints it.
func openRun(profile, metaFile string) error {
	openedRun, err := run.Open(profile, metaFile)
	if err == nil {
		fmt.Println("run", openedRun.Directory)
	}

	return err
}

// sealCompletedPcaps seals the pcaps a recording run has finished.
func sealCompletedPcaps(recordingRun run.Run) error {
	sealedCount, err := recordingRun.SealCompleted()
	if err == nil {
		fmt.Printf("%s: %d pcaps sealed\n", recordingRun.Directory, sealedCount)
	}

	return err
}

// sealRun seals a run once recording is done.
func sealRun(finishedRun run.Run) error {
	if err := finishedRun.SealAll(); err != nil {
		return err
	}

	fmt.Println("sealed", finishedRun.Directory)

	return nil
}

// listRuns prints one table row per run under the runs root.
//
// Columns:
//   - PROCESSED: derived/ is complete.
//   - DIRTY: the recording binary's tree state; "unrecorded" when meta.json
//     has no tlsinv entry.
func listRuns() error {
	runs, err := run.List()
	if err != nil {
		return err
	}

	if len(runs) == 0 {
		fmt.Printf("no runs in %s (set TLSINV_RUNS to the runs directory)\n", run.AbsoluteRoot())
		return nil
	}

	fmt.Println("runs in", run.AbsoluteRoot())
	table := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(table, "RUN\tPROFILE\tPCAPS\tPROCESSED\tDIRTY")
	for _, listedRun := range runs {
		pcaps, err := listedRun.Pcaps()
		if err != nil {
			return err
		}

		var meta struct {
			Code *run.Code `json:"tlsinv"`
		}
		if err := listedRun.ReadMeta(&meta); err != nil {
			return err
		}

		dirty := "unrecorded"
		if meta.Code != nil {
			dirty = strconv.FormatBool(meta.Code.Dirty)
		}

		fmt.Fprintf(table, "%s\t%s\t%d\t%t\t%s\n", listedRun.ID(), listedRun.Profile(), len(pcaps), listedRun.RequireDerived() == nil, dirty)
	}

	return table.Flush()
}
