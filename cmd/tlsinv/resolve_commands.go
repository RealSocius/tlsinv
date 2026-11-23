package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/resolve"
	"github.com/RealSocius/tlsinv/run"
)

// bootstrapFlags are the resampling flags resolve and resolve apply share.
type bootstrapFlags struct {
	resamples *int
	unit      *string
	seed      *uint64
}

// resolveCommand runs 'tlsinv resolve <run> [flags]', or 'resolve apply'
// when the first argument is "apply" and a result directory and run follow.
func resolveCommand(arguments []string) error {
	if len(arguments) >= 3 && arguments[0] == "apply" {
		return resolveApply(arguments[1], arguments[2], arguments[3:])
	}

	return resolveEvaluate(arguments)
}

// resolveEvaluate fits, calibrates and tests the resolver on one run and
// prints the result directory.
//
// Flags:
//   - --split (required): the YAML naming the fit, calibration and test part.
//   - --alpha: zero chooses the smoothing on the fit part.
//   - --holdout: classes kept out of fitting and calibration.
func resolveEvaluate(arguments []string) error {
	if len(arguments) < 1 || strings.HasPrefix(arguments[0], "-") {
		return fmt.Errorf("usage: tlsinv resolve <run> --split <yaml> --stacks <csv>")
	}

	labelledRun, err := run.Resolve(arguments[0])
	if err != nil {
		return err
	}

	flags := flag.NewFlagSet("resolve", flag.ContinueOnError)
	splitFile := flags.String("split", "", "which hosts and times form the fit, calibration and test part")
	stacks := flags.String("stacks", "", "program,stack mapping for --level stack")
	level := flags.String("level", resolve.LevelStack, "label level: stack or program")
	window := flags.Duration("window", 10*time.Minute, "repeated observations within this window count once")
	bootstrap := registerBootstrapFlags(flags)
	alpha := flags.Float64("alpha", 0, "fix the smoothing in advance instead of choosing it on the fit part")
	holdout := flags.String("holdout", "", "comma-separated classes kept out of fitting and calibration")
	if err := flags.Parse(arguments[1:]); err != nil {
		return err
	}

	if *splitFile == "" {
		return fmt.Errorf("resolve needs --split")
	}

	split, err := resolve.ReadSplit(*splitFile)
	if err != nil {
		return err
	}

	resultDirectory, err := resolve.Evaluate(labelledRun, resolve.EvaluationOptions{
		Split:     split,
		StacksCSV: *stacks,
		Level:     *level,
		Window:    *window,
		Resamples: *bootstrap.resamples,
		Unit:      *bootstrap.unit,
		Seed:      *bootstrap.seed,
		Alpha:     *alpha,
		Holdout:   commaSeparatedList(*holdout),
	}, os.Stdout)
	if err == nil {
		fmt.Println("results in", resultDirectory)
	}

	return err
}

// resolveApply predicts another run with the model saved in modelDirectory;
// with --stacks it measures the model on the run's labels instead.
func resolveApply(modelDirectory, runArgument string, arguments []string) error {
	targetRun, err := run.Resolve(runArgument)
	if err != nil {
		return err
	}

	flags := flag.NewFlagSet("resolve apply", flag.ContinueOnError)
	stacks := flags.String("stacks", "", "program,stack mapping of the run's processes: measure on its labels instead of only predicting")
	bootstrap := registerBootstrapFlags(flags)
	if err := flags.Parse(arguments); err != nil {
		return err
	}

	if *stacks == "" {
		predictionsDirectory, err := resolve.Apply(targetRun, modelDirectory, os.Stdout)
		if err == nil {
			fmt.Println("predictions in", predictionsDirectory)
		}

		return err
	}

	resultDirectory, err := resolve.MeasureSaved(targetRun, modelDirectory, *stacks, resolve.BootstrapSettings{
		Resamples: *bootstrap.resamples,
		Unit:      *bootstrap.unit,
		Seed:      *bootstrap.seed,
	}, os.Stdout)
	if err == nil {
		fmt.Println("results in", resultDirectory)
	}

	return err
}

// registerBootstrapFlags adds --resamples, --unit and --seed to flags.
func registerBootstrapFlags(flags *flag.FlagSet) bootstrapFlags {
	return bootstrapFlags{
		resamples: flags.Int("resamples", 2000, "bootstrap resamples"),
		unit:      flags.String("unit", resolve.UnitObservation, "bootstrap unit: observation or host"),
		seed:      flags.Uint64("seed", 1, "bootstrap seed"),
	}
}

// commaSeparatedList splits a comma-separated flag value; empty is nil.
func commaSeparatedList(value string) []string {
	if value == "" {
		return nil
	}

	return strings.Split(value, ",")
}
