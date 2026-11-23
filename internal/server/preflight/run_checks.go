// Package preflight looks at an ssh server without changing anything.
package preflight

import (
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

func Test(server *model.Server) ([]model.Check, error) {
	if err := model.RequireSSH(server, "test"); err != nil {
		return nil, err
	}

	// One connection for all checks: each runs in its own subshell, and its
	// exit code and output come back framed by markers.
	checks := serverChecks(server)
	calls := make([]string, 0, len(checks))
	for i, pending := range checks {
		calls = append(calls, "run_check "+strconv.Itoa(i)+" "+pending.call)
	}

	framedOutput, err := remote.Run(server, remote.Script(server, calls...))
	if err != nil && framedOutput == "" {
		return []model.Check{{Name: "reachable", OK: false, Detail: remote.LastLine(err.Error())}}, nil
	}

	findings := parseChecks(framedOutput, checks)
	ordered := make([]model.Check, 0, len(checks))
	for i, pending := range checks {
		finding, ok := findings[i]
		if !ok {
			finding = model.Check{Name: pending.name, Detail: "no result from the server"}
		}
		ordered = append(ordered, finding)
	}

	return ordered, nil
}

// parseChecks reads the output of run_check per check index.
func parseChecks(framedOutput string, checks []pendingCheck) map[int]model.Check {
	findings := map[int]model.Check{}
	current, checkLines := -1, []string(nil)
	for _, outputLine := range strings.Split(framedOutput, "\n") {
		switch {
		case strings.HasPrefix(outputLine, "@@rc "):
			if current >= 0 {
				findings[current] = model.Check{
					Name:   checks[current].name,
					OK:     strings.TrimPrefix(outputLine, "@@rc ") == "0",
					Detail: strings.Join(strings.Fields(strings.Join(checkLines, " ")), " "),
				}
			}
			current, checkLines = -1, nil
		case strings.HasPrefix(outputLine, "@@"):
			if index, err := strconv.Atoi(outputLine[2:]); err == nil {
				current, checkLines = index, nil
			}
		case current >= 0:
			checkLines = append(checkLines, outputLine)
		}
	}

	return findings
}
