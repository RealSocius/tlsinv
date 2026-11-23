package main

import (
	"fmt"
	"os"

	"github.com/RealSocius/tlsinv/internal/server"
)

// serverCommand runs 'tlsinv server <action> <name>' against one ssh server
// from the config.
func serverCommand(arguments []string) error {
	if len(arguments) != 2 {
		return fmt.Errorf("usage: tlsinv server test|deploy|start|stop|status|sync|remove <name>")
	}

	config, err := server.LoadConfig()
	if err != nil {
		return err
	}

	target, err := config.Server(arguments[1])
	if err != nil {
		return err
	}

	switch arguments[0] {
	case "test":
		return testServer(target)
	case "deploy":
		return deployServer(target)
	case "start":
		startOutput, err := server.Start(target)
		fmt.Println(startOutput)
		return err
	case "stop":
		return server.Stop(target)
	case "status":
		statusLines, err := server.Status(target)
		fmt.Println(statusLines)
		return err
	case "sync":
		return server.Sync(config, target, os.Stdout)
	case "remove":
		return server.Remove(target, os.Stdout)
	default:
		return fmt.Errorf("unknown server command %q", arguments[0])
	}
}

// testServer prints the checks of one server and fails if any failed.
func testServer(target *server.Server) error {
	checks, err := server.Test(target)
	if err != nil {
		return err
	}

	if failed := server.PrintChecks(os.Stdout, checks); failed > 0 {
		return fmt.Errorf("%d checks failed", failed)
	}

	return nil
}

// deployServer installs the linux binary next to this one on the server.
func deployServer(target *server.Server) error {
	binary, err := server.LinuxBinary()
	if err != nil {
		return err
	}

	return server.Deploy(target, binary, os.Stdout)
}
