package preflight

import (
	"fmt"
	"io"

	"github.com/RealSocius/tlsinv/internal/server/model"
)

func PrintChecks(writer io.Writer, checks []model.Check) int {
	failed := 0
	for _, finding := range checks {
		mark := "ok  "
		if !finding.OK {
			mark, failed = "FAIL", failed+1
		}
		fmt.Fprintf(writer, "%s %-24s %s\n", mark, finding.Name, finding.Detail)
	}

	return failed
}
