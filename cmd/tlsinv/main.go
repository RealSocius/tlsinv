// Command tlsinv is passive asset discovery from TLS metadata.
//
// Files:
//   - main.go: usage text and dispatch to the command groups.
//   - build_commands.go: build, version.
//   - capture_commands.go: capture start|stop|status|refresh.
//   - run_commands.go: run open|seal|seal-completed, runs.
//   - pipeline_commands.go: process, label, verify, integrity.
//   - resolve_commands.go: resolve, resolve apply.
//   - server_commands.go: server test|deploy|start|stop|status|sync|remove.
//   - view_commands.go: inventory, graph.
package main

import (
	"fmt"
	"os"

	"github.com/RealSocius/tlsinv/capture/attribution"
	"github.com/RealSocius/tlsinv/internal/tui"
)

const usage = `tlsinv: passive asset discovery from TLS metadata

  tlsinv                                the terminal UI: servers and inventory
  tlsinv build                          build the sensor and verify images
  tlsinv version                        the commit this binary was built from
  tlsinv server test|deploy|start|stop|status|sync|remove <name>
                                        an ssh server from the config
  tlsinv capture start <interface>... [--rotate 5m] [--sample-every 1h --sample-for 5m]
                       [--into <run> --as <name>] [--native] [--oracle]
                                        start the sensor: Zeek records, pcaps all the
                                        time or in windows; --native: tcpdump only.
                                        docker:<network> records a network's bridge;
                                        several interfaces share one run
  tlsinv capture stop | status
  tlsinv capture refresh                map the recorded networks' containers again and
                                        follow blue/green switches (run by a timer)
  tlsinv oracle                         print one JSON line per connection (root)
  tlsinv run open <profile> <meta.json> open a run several sensors record into
  tlsinv run seal <run>                 seal it once recording is done
  tlsinv run seal-completed <run>       seal the pcaps a recording run has finished
  tlsinv runs                           list runs
  tlsinv process [--rebuild] <run>      records, pcaps -> derived/ssl.parquet;
                                        --rebuild keeps the old derived/ aside
  tlsinv label <run>                    join handshakes with oracle records
  tlsinv resolve <run> --split <yaml> --stacks <csv> [--level stack] [--window 10m]
                       [--resamples 2000] [--unit observation|host] [--seed 1] [--alpha 0]
                       [--holdout class,...]
                                        fit, calibrate and test the resolver
  tlsinv resolve apply <result dir> <run> [--stacks <csv> --unit observation|host]
                                        predict another run with a saved model;
                                        with --stacks, measure it on the run's labels
  tlsinv verify <run>                   recompute every JA4 independently
  tlsinv integrity <run> [host ip...]   checksums, hosts without JA4, gaps
  tlsinv inventory                      hosts and services of every server, as JSON
  tlsinv graph [--format mermaid|dot]   who calls whom, internal and external by class

<run> is a run directory, a unique prefix of its id, or "latest". Runs live
in $TLSINV_RUNS, default ./runs.
`

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tlsinv:", err)
		os.Exit(1)
	}
}

// dispatch runs the command named by the first argument; none opens the
// terminal UI, or prints the usage when stdout is not a terminal.
func dispatch(arguments []string) error {
	if len(arguments) == 0 && isTerminal() {
		return tui.Run()
	}
	if len(arguments) == 0 || arguments[0] == "help" || arguments[0] == "-h" || arguments[0] == "--help" {
		fmt.Print(usage)
		return nil
	}

	switch arguments[0] {
	case "build":
		return buildImages()
	case "capture":
		return captureCommand(arguments[1:])
	case "version":
		return printVersion()
	case "server":
		return serverCommand(arguments[1:])
	case "oracle":
		return attribution.Trace(os.Stdout, os.Stderr)
	case "run":
		return runCommand(arguments[1:])
	case "runs":
		return listRuns()
	case "inventory":
		return printInventory()
	case "graph":
		return graphCommand(arguments[1:])
	case "resolve":
		return resolveCommand(arguments[1:])
	case "process", "label", "verify", "integrity":
		return pipelineStepCommand(arguments)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", arguments[0], usage)
	}
}

// isTerminal keeps pipes and cron on plain output: without a terminal there is
// no one to drive the UI.
func isTerminal() bool {
	stdoutStat, err := os.Stdout.Stat()
	return err == nil && stdoutStat.Mode()&os.ModeCharDevice != 0
}
