package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
)

func Run() error {
	config, err := server.LoadConfig()
	if err != nil {
		return err
	}

	model := New(config)
	if len(config.Servers) == 0 {
		model.statusLine.Report("no servers yet: press n to add one (config: " + config.Path() + ")")
	}

	_, err = tea.NewProgram(model).Run()

	return err
}
