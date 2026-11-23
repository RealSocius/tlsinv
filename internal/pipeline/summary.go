package pipeline

import (
	_ "embed"
	"fmt"

	"github.com/RealSocius/tlsinv/internal/tool/duckdb"
	"github.com/RealSocius/tlsinv/run"
)

var (
	//go:embed summary_process.sql
	summaryProcess string
	//go:embed summary_label.sql
	summaryLabel string
	//go:embed summary_verify.sql
	summaryVerify string
	//go:embed summary_integrity.sql
	summaryIntegrity string
)

// stepSummaries is the query that summarises what each step found.
var stepSummaries = map[Step]string{
	StepProcess:   summaryProcess,
	StepLabel:     summaryLabel,
	StepVerify:    summaryVerify,
	StepIntegrity: summaryIntegrity,
}

// summaryFiles are the run files the summary queries read, as DuckDB
// variables.
var summaryFiles = []duckdb.Variable{
	{Name: "ssl", Value: run.SSL},
	{Name: "labelled", Value: run.Labelled},
	{Name: "ja4_verify", Value: run.JA4Verify},
	{Name: "per_host_day", Value: run.PerHostDay},
	{Name: "gaps", Value: run.Gaps},
}

// Summary is one line on what a finished step found.
func Summary(recording run.Run, step Step) (string, error) {
	summary, ok := stepSummaries[step]
	if !ok {
		return "", fmt.Errorf("unknown step %q", step)
	}

	return duckdb.Scalar(recording.Directory, duckdb.Script(summaryFiles, summary))
}
