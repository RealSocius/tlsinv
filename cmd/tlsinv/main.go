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
	"github.com/RealSocius/tlsinv/internal/tui"
	"github.com/RealSocius/tlsinv/kit"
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
		for _, image := range []string{docker.SensorImage, docker.VerifyImage} {
			fmt.Fprintln(os.Stderr, "building", image)
			if err := docker.Build(image, os.Stderr); err != nil {
				return err
			}
			fmt.Println("built", image)
		}
		return nil
	case "capture":
		return captureCmd(args[1:])
	case "version":
		code, err := run.CurrentCode()
		if err != nil {
			return err
		}
		fmt.Printf("tlsinv %s dirty=%t\n", code.Commit, code.Dirty)
		return nil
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
		format := fs.String("format", "mermaid", "mermaid or dot")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return graph(*format)
	case "resolve":
		return resolveRun(args[1:])
	case "process", "label", "verify", "integrity":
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
		switch args[0] {
		case "process":
			if rebuild {
				kept, err := r.SetDerivedAside()
				if err != nil {
					return err
				}
				fmt.Println("kept the previous derived/ as", kept)
			}
			err := ingest.Process(r, os.Stdout)
			if errors.Is(err, ingest.ErrNothingCompleted) {
				fmt.Println(err)
				return nil
			}
			return err
		case "label":
			return evaluate.Label(r, os.Stdout)
		case "verify":
			return evaluate.Verify(r, os.Stdout)
		default:
			return evaluate.Check(r, args[2:], os.Stdout)
		}
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func captureCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: tlsinv capture start <interface> | stop | status")
	}
	switch args[0] {
	case "start":
		fs := flag.NewFlagSet("capture start", flag.ContinueOnError)
		rotate := fs.Duration("rotate", capture.DefaultRotate, "close a pcap every interval")
		into := fs.String("into", "", "record into this open run")
		as := fs.String("as", "", "sensor name inside the run")
		native := fs.Bool("native", false, "record with the host's tcpdump under systemd, without Docker")
		oracle := fs.Bool("oracle", false, "also record which process opened each connection")
		every := fs.Duration("sample-every", 0, "record pcaps only at the start of every interval")
		window := fs.Duration("sample-for", 0, "length of each pcap window")
		var specs []string
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "-") {
				break
			}
			specs = append(specs, a)
		}
		if len(specs) == 0 {
			return fmt.Errorf("usage: tlsinv capture start <interface>... [--rotate 5m] [--into <run> --as <name>] [--oracle]")
		}
		if err := fs.Parse(args[1+len(specs):]); err != nil {
			return err
		}
		opts := capture.Options{Into: *into, As: *as, Rotate: *rotate, Native: *native}
		if *every != 0 || *window != 0 {
			opts.Sample = &capture.Sample{Every: capture.Duration(*every), For: capture.Duration(*window), Offset: "random per interval"}
		}
		var r run.Run
		var err error
		if len(specs) == 1 && !*oracle && !strings.HasPrefix(specs[0], "docker:") {
			r, err = capture.Start(specs[0], opts)
		} else {
			r, err = capture.StartAll(specs, opts, *oracle)
		}
		if err == nil {
			fmt.Println("run", r.Dir)
		}
		return err
	case "refresh":
		fs := flag.NewFlagSet("capture refresh", flag.ContinueOnError)
		rotate := fs.Duration("rotate", capture.DefaultRotate, "close a pcap every interval")
		every := fs.Duration("sample-every", 0, "record pcaps only at the start of every interval")
		window := fs.Duration("sample-for", 0, "length of each pcap window")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		opts := capture.Options{Rotate: *rotate}
		if *every != 0 || *window != 0 {
			opts.Sample = &capture.Sample{Every: capture.Duration(*every), For: capture.Duration(*window), Offset: "random per interval"}
		}
		return capture.Refresh(opts)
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
	cfg, err := kit.LoadConfig()
	if err != nil {
		return err
	}
	all := map[string][]kit.Host{}
	for i := range cfg.Servers {
		hosts, err := kit.Inventory(&cfg.Servers[i])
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
	cfg, err := kit.LoadConfig()
	if err != nil {
		return err
	}
	var edges []kit.Edge
	for i := range cfg.Servers {
		e, err := kit.Edges(cfg, &cfg.Servers[i])
		if err != nil {
			return err
		}
		edges = append(edges, e...)
	}
	out, err := kit.Graph(cfg, edges, format)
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
	cfg, err := kit.LoadConfig()
	if err != nil {
		return err
	}
	s, err := cfg.Server(args[1])
	if err != nil {
		return err
	}
	switch args[0] {
	case "test":
		checks, err := kit.Test(s)
		if err != nil {
			return err
		}
		failed := 0
		for _, c := range checks {
			mark := "ok  "
			if !c.OK {
				mark, failed = "FAIL", failed+1
			}
			fmt.Printf("%s %-24s %s\n", mark, c.Name, c.Detail)
		}
		if failed > 0 {
			return fmt.Errorf("%d checks failed", failed)
		}
		return nil
	case "deploy":
		binary, err := kit.LinuxBinary()
		if err != nil {
			return err
		}
		return kit.Deploy(s, binary, os.Stdout)
	case "start":
		out, err := kit.Start(s)
		fmt.Println(out)
		return err
	case "stop":
		return kit.Stop(s)
	case "status":
		out, err := kit.Status(s)
		fmt.Println(out)
		return err
	case "sync":
		return kit.Sync(cfg, s, os.Stdout)
	case "remove":
		return kit.Remove(s, os.Stdout)
	default:
		return fmt.Errorf("unknown server command %q", args[0])
	}
}

func resolveRun(args []string) error {
	if len(args) >= 3 && args[0] == "apply" {
		r, err := run.Resolve(args[2])
		if err != nil {
			return err
		}
		fs := flag.NewFlagSet("resolve apply", flag.ContinueOnError)
		stacks := fs.String("stacks", "", "program,stack mapping of the run's processes: measure on its labels instead of only predicting")
		resamples := fs.Int("resamples", 2000, "bootstrap resamples")
		unit := fs.String("unit", "observation", "bootstrap unit: observation or host")
		seed := fs.Uint64("seed", 1, "bootstrap seed")
		if err := fs.Parse(args[3:]); err != nil {
			return err
		}
		if *stacks == "" {
			out, err := resolve.Apply(r, args[1], os.Stdout)
			if err == nil {
				fmt.Println("predictions in", out)
			}
			return err
		}
		out, err := resolve.Test(r, args[1], resolve.Options{StacksCSV: *stacks, Resamples: *resamples, Unit: *unit, Seed: *seed}, os.Stdout)
		if err == nil {
			fmt.Println("results in", out)
		}
		return err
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
	level := fs.String("level", "stack", "label level: stack or program")
	window := fs.Duration("window", 10*time.Minute, "repeated observations within this window count once")
	resamples := fs.Int("resamples", 2000, "bootstrap resamples")
	unit := fs.String("unit", "observation", "bootstrap unit: observation or host")
	seed := fs.Uint64("seed", 1, "bootstrap seed")
	alpha := fs.Float64("alpha", 0, "fix the smoothing in advance instead of choosing it on the fit part")
	holdout := fs.String("holdout", "", "comma-separated classes kept out of fitting and calibration (E4)")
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

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}
