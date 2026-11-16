// Command tlsinv is passive asset discovery from TLS metadata.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/RealSocius/tlsinv/capture"
	"github.com/RealSocius/tlsinv/evaluate"
	groundtruth "github.com/RealSocius/tlsinv/ground-truth"
	"github.com/RealSocius/tlsinv/ingest"
	"github.com/RealSocius/tlsinv/internal/docker"
	"github.com/RealSocius/tlsinv/internal/pipeline"
	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/store"
	"github.com/RealSocius/tlsinv/internal/topology"
	"github.com/RealSocius/tlsinv/internal/tui"
	"github.com/RealSocius/tlsinv/resolve"
	"github.com/RealSocius/tlsinv/run"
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

func dispatch(args []string) error {
	if len(args) == 0 && isTerminal() {
		return tui.Run()
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "build":
		return buildImages()
	case "capture":
		return captureCmd(args[1:])
	case "version":
		return printVersion()
	case "server":
		return serverCmd(args[1:])
	case "oracle":
		return groundtruth.Oracle(os.Stdout)
	case "run":
		return runCmd(args[1:])
	case "runs":
		return listRuns()
	case "inventory":
		return inventory()
	case "graph":
		fs := flag.NewFlagSet("graph", flag.ContinueOnError)
		format := fs.String("format", topology.FormatMermaid, "mermaid or dot")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return graph(*format)
	case "resolve":
		return resolveRun(args[1:])
	case "process", "label", "verify", "integrity":
		return runStep(args)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func buildImages() error {
	for _, b := range []struct {
		image      string
		dockerfile []byte
	}{
		{docker.SensorImage, capture.Dockerfile},
		{docker.VerifyImage, evaluate.VerifyDockerfile},
	} {
		fmt.Fprintln(os.Stderr, "building", b.image)
		if err := docker.Build(b.image, b.dockerfile, os.Stderr); err != nil {
			return err
		}
		fmt.Println("built", b.image)
	}
	return nil
}

func printVersion() error {
	code, err := run.CurrentCode()
	if err != nil {
		return err
	}
	fmt.Printf("tlsinv %s dirty=%t\n", code.Commit, code.Dirty)
	return nil
}

func runStep(args []string) error {
	rebuild := args[0] == "process" && len(args) > 1 && args[1] == "--rebuild"
	if rebuild {
		args = append(args[:1], args[2:]...)
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: tlsinv %s <run>", args[0])
	}
	r, err := run.Resolve(args[1])
	if err != nil {
		return err
	}
	if rebuild {
		kept, err := r.SetDerivedAside()
		if err != nil {
			return err
		}
		fmt.Println("kept the previous derived/ as", kept)
	}
	step := pipeline.Step(args[0])
	err = pipeline.RunLocal(r, step, args[2:], os.Stdout)
	if step == pipeline.StepProcess && errors.Is(err, ingest.ErrNothingCompleted) {
		fmt.Println(err)
		return nil
	}
	return err
}

func captureCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: tlsinv capture start <interface> | stop | status")
	}
	switch args[0] {
	case "start":
		return captureStart(args[1:])
	case "refresh":
		fs := flag.NewFlagSet("capture refresh", flag.ContinueOnError)
		recording := recordingFlags(fs)
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return capture.Refresh(recording())
	case "stop":
		return capture.Stop()
	case "status":
		status, err := capture.Status()
		fmt.Println(status)
		return err
	default:
		return fmt.Errorf("unknown capture command %q", args[0])
	}
}

func captureStart(args []string) error {
	fs := flag.NewFlagSet("capture start", flag.ContinueOnError)
	recording := recordingFlags(fs)
	into := fs.String("into", "", "record into this open run")
	as := fs.String("as", "", "sensor name inside the run")
	native := fs.Bool("native", false, "record with the host's tcpdump under systemd, without Docker")
	oracle := fs.Bool("oracle", false, "also record which process opened each connection")
	specs := leadingOperands(args)
	if len(specs) == 0 {
		return fmt.Errorf("usage: tlsinv capture start <interface>... [--rotate 5m] [--into <run> --as <name>] [--oracle]")
	}
	if err := fs.Parse(args[len(specs):]); err != nil {
		return err
	}
	opts := recording()
	opts.Into, opts.As, opts.Native = *into, *as, *native
	var r run.Run
	var err error
	if len(specs) == 1 && !*oracle && !strings.HasPrefix(specs[0], capture.NetworkPrefix) {
		r, err = capture.Start(specs[0], opts)
	} else {
		r, err = capture.StartAll(specs, opts, *oracle)
	}
	if err == nil {
		fmt.Println("run", r.Dir)
	}
	return err
}

func recordingFlags(fs *flag.FlagSet) func() capture.Options {
	rotate := fs.Duration("rotate", capture.DefaultRotate, "close a pcap every interval")
	every := fs.Duration("sample-every", 0, "record pcaps only at the start of every interval")
	window := fs.Duration("sample-for", 0, "length of each pcap window")
	return func() capture.Options {
		return capture.Options{Rotate: *rotate, Sample: capture.NewSample(*every, *window)}
	}
}

// leadingOperands are the arguments before the first flag: the interfaces
// come before the flags, and flag.Parse stops at the first non-flag.
func leadingOperands(args []string) []string {
	var operands []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			break
		}
		operands = append(operands, a)
	}
	return operands
}

func listRuns() error {
	runs, err := run.List()
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		fmt.Printf("no runs in %s (set TLSINV_RUNS to the runs directory)\n", run.AbsRoot())
		return nil
	}
	fmt.Println("runs in", run.AbsRoot())
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "RUN\tPROFILE\tPCAPS\tPROCESSED\tDIRTY")
	for _, r := range runs {
		pcaps, err := r.Pcaps()
		if err != nil {
			return err
		}
		var meta struct {
			Code *run.Code `json:"tlsinv"`
		}
		if err := r.ReadMeta(&meta); err != nil {
			return err
		}
		dirty := "unrecorded"
		if meta.Code != nil {
			dirty = strconv.FormatBool(meta.Code.Dirty)
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%t\t%s\n", r.ID(), r.Profile(), len(pcaps), r.RequireDerived() == nil, dirty)
	}
	return w.Flush()
}

// isTerminal keeps pipes and cron on plain output: without a terminal there is
// no one to drive the UI.
func isTerminal() bool {
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func inventory() error {
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	all := map[string][]store.Host{}
	for i := range cfg.Servers {
		hosts, err := store.Inventory(&cfg.Servers[i])
		if err != nil {
			return err
		}
		all[cfg.Servers[i].Name] = hosts
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(all)
}

func runCmd(args []string) error {
	switch {
	case len(args) == 3 && args[0] == "open":
		r, err := run.Open(args[1], args[2])
		if err == nil {
			fmt.Println("run", r.Dir)
		}
		return err
	case len(args) == 2 && args[0] == "seal-completed":
		r, err := run.Resolve(args[1])
		if err != nil {
			return err
		}
		n, err := r.SealCompleted()
		if err == nil {
			fmt.Printf("%s: %d pcaps sealed\n", r.Dir, n)
		}
		return err
	case len(args) == 2 && args[0] == "seal":
		r, err := run.Resolve(args[1])
		if err != nil {
			return err
		}
		if err := r.SealAll(); err != nil {
			return err
		}
		fmt.Println("sealed", r.Dir)
		return nil
	default:
		return fmt.Errorf("usage: tlsinv run open <profile> <meta.json> | tlsinv run seal <run>")
	}
}

func graph(format string) error {
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	classes := cfg.Classes()
	var edges []topology.Edge
	for i := range cfg.Servers {
		e, err := store.Edges(classes, &cfg.Servers[i])
		if err != nil {
			return err
		}
		edges = append(edges, e...)
	}
	out, err := topology.Graph(classes, topology.NewMap(edges), format)
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}

func serverCmd(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: tlsinv server test|deploy|start|stop|status|sync|remove <name>")
	}
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	s, err := cfg.Server(args[1])
	if err != nil {
		return err
	}
	switch args[0] {
	case "test":
		checks, err := server.Test(s)
		if err != nil {
			return err
		}
		if failed := server.PrintChecks(os.Stdout, checks); failed > 0 {
			return fmt.Errorf("%d checks failed", failed)
		}
		return nil
	case "deploy":
		binary, err := server.LinuxBinary()
		if err != nil {
			return err
		}
		return server.Deploy(s, binary, os.Stdout)
	case "start":
		out, err := server.Start(s)
		fmt.Println(out)
		return err
	case "stop":
		return server.Stop(s)
	case "status":
		out, err := server.Status(s)
		fmt.Println(out)
		return err
	case "sync":
		return server.Sync(cfg, s, os.Stdout)
	case "remove":
		return server.Remove(s, os.Stdout)
	default:
		return fmt.Errorf("unknown server command %q", args[0])
	}
}

func resolveRun(args []string) error {
	if len(args) >= 3 && args[0] == "apply" {
		return resolveApply(args[1], args[2], args[3:])
	}
	if len(args) < 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: tlsinv resolve <run> --split <yaml> --stacks <csv>")
	}
	r, err := run.Resolve(args[0])
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("resolve", flag.ContinueOnError)
	splitFile := fs.String("split", "", "which hosts and times form the fit, calibration and test part")
	stacks := fs.String("stacks", "", "program,stack mapping for --level stack")
	level := fs.String("level", resolve.LevelStack, "label level: stack or program")
	window := fs.Duration("window", 10*time.Minute, "repeated observations within this window count once")
	resamples := fs.Int("resamples", 2000, "bootstrap resamples")
	unit := fs.String("unit", resolve.UnitObservation, "bootstrap unit: observation or host")
	seed := fs.Uint64("seed", 1, "bootstrap seed")
	alpha := fs.Float64("alpha", 0, "fix the smoothing in advance instead of choosing it on the fit part")
	holdout := fs.String("holdout", "", "comma-separated classes kept out of fitting and calibration")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *splitFile == "" {
		return fmt.Errorf("resolve needs --split")
	}
	split, err := resolve.ReadSplit(*splitFile)
	if err != nil {
		return err
	}
	out, err := resolve.Evaluate(r, resolve.Options{Split: split, StacksCSV: *stacks, Level: *level, Window: *window,
		Resamples: *resamples, Unit: *unit, Seed: *seed, Alpha: *alpha, Holdout: splitList(*holdout)}, os.Stdout)
	if err == nil {
		fmt.Println("results in", out)
	}
	return err
}

func resolveApply(modelDir, runArg string, args []string) error {
	r, err := run.Resolve(runArg)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("resolve apply", flag.ContinueOnError)
	stacks := fs.String("stacks", "", "program,stack mapping of the run's processes: measure on its labels instead of only predicting")
	resamples := fs.Int("resamples", 2000, "bootstrap resamples")
	unit := fs.String("unit", resolve.UnitObservation, "bootstrap unit: observation or host")
	seed := fs.Uint64("seed", 1, "bootstrap seed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *stacks == "" {
		out, err := resolve.Apply(r, modelDir, os.Stdout)
		if err == nil {
			fmt.Println("predictions in", out)
		}
		return err
	}
	out, err := resolve.Test(r, modelDir, resolve.Options{StacksCSV: *stacks, Resamples: *resamples, Unit: *unit, Seed: *seed}, os.Stdout)
	if err == nil {
		fmt.Println("results in", out)
	}
	return err
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}
