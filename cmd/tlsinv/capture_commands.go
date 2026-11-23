package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/capture"
	"github.com/RealSocius/tlsinv/capture/model"
)

// recordingFlags are the pcap flags start and refresh share.
//
// Fields:
//   - rotate: close a pcap every interval.
//   - sampleEvery, sampleFor: pcap windows; zero means all the time.
type recordingFlags struct {
	rotate      *time.Duration
	sampleEvery *time.Duration
	sampleFor   *time.Duration
}

// captureCommand runs 'tlsinv capture start|refresh|stop|status'.
func captureCommand(arguments []string) error {
	if len(arguments) == 0 {
		return fmt.Errorf("usage: tlsinv capture start <interface> | stop | status")
	}

	switch arguments[0] {
	case "start":
		return captureStart(arguments[1:])
	case "refresh":
		return captureRefresh(arguments[1:])
	case "stop":
		return capture.Stop(os.Stdout)
	case "status":
		statusLines, err := capture.Status()
		fmt.Println(statusLines)
		return err
	default:
		return fmt.Errorf("unknown capture command %q", arguments[0])
	}
}

// captureStart starts sensors on the leading interfaces and prints the run.
// One plain interface without --oracle starts a single sensor.
//
// Flags:
//   - --rotate, --sample-every, --sample-for: see recordingFlags.
//   - --into, --as: record into an open run under this sensor name.
//   - --native: host tcpdump under systemd instead of Docker.
//   - --oracle: also record which process opened each connection.
func captureStart(arguments []string) error {
	flags := flag.NewFlagSet("capture start", flag.ContinueOnError)
	pcapFlags := registerRecordingFlags(flags)
	into := flags.String("into", "", "record into this open run")
	sensorName := flags.String("as", "", "sensor name inside the run")
	native := flags.Bool("native", false, "record with the host's tcpdump under systemd, without Docker")
	oracle := flags.Bool("oracle", false, "also record which process opened each connection")
	sources := leadingOperands(arguments)
	if len(sources) == 0 {
		return fmt.Errorf("usage: tlsinv capture start <interface>... [--rotate 5m] [--into <run> --as <name>] [--oracle]")
	}

	if err := flags.Parse(arguments[len(sources):]); err != nil {
		return err
	}

	sensorOptions := pcapFlags.sensorOptions()
	sensorOptions.Into, sensorOptions.As, sensorOptions.Native = *into, *sensorName, *native

	startedRun, err := capture.Start(sources, sensorOptions, *oracle, os.Stdout)
	if err == nil {
		fmt.Println("run", startedRun.Directory)
	}

	return err
}

// captureRefresh reconciles the sensors with the recorded Docker networks.
func captureRefresh(arguments []string) error {
	flags := flag.NewFlagSet("capture refresh", flag.ContinueOnError)
	pcapFlags := registerRecordingFlags(flags)
	if err := flags.Parse(arguments); err != nil {
		return err
	}

	return capture.Refresh(pcapFlags.sensorOptions(), os.Stdout)
}

// registerRecordingFlags adds --rotate, --sample-every and --sample-for to
// flags.
func registerRecordingFlags(flags *flag.FlagSet) recordingFlags {
	return recordingFlags{
		rotate:      flags.Duration("rotate", model.DefaultRotate, "close a pcap every interval"),
		sampleEvery: flags.Duration("sample-every", 0, "record pcaps only at the start of every interval"),
		sampleFor:   flags.Duration("sample-for", 0, "length of each pcap window"),
	}
}

// sensorOptions are the parsed flags as sensor options.
func (pcapFlags recordingFlags) sensorOptions() model.SensorOptions {
	return model.SensorOptions{
		Rotate: *pcapFlags.rotate,
		Sample: model.NewPcapSample(*pcapFlags.sampleEvery, *pcapFlags.sampleFor),
	}
}

// leadingOperands are the arguments before the first flag: the interfaces
// come before the flags, and flag.Parse stops at the first non-flag.
func leadingOperands(arguments []string) []string {
	firstFlag := slices.IndexFunc(arguments, isFlag)
	if firstFlag < 0 {
		return arguments
	}

	return arguments[:firstFlag]
}

func isFlag(argument string) bool { return strings.HasPrefix(argument, "-") }
