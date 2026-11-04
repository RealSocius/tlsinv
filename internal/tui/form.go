package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/kit"
)

type field struct {
	label string
	help  string
	input textinput.Model
}

type serverForm struct {
	fields []field
	active int
	err    string
}

const (
	fieldName = iota
	fieldType
	fieldTarget
	fieldRuns
	fieldInterface
	fieldRotate
)

func newServerForm() serverForm {
	mk := func(label, help, value string) field {
		in := textinput.New()
		in.SetValue(value)
		in.Prompt = ""
		return field{label: label, help: help, input: in}
	}
	return serverForm{fields: []field{
		mk("Name", "how the server is shown, e.g. lab or hv-nonprod", ""),
		mk("Connection", "local (a runs directory here) or ssh", "local"),
		mk("SSH target", "host from ~/.ssh/config; empty for local", ""),
		mk("Runs directory", "where its runs live on the server, e.g. /var/lib/tlsinv/runs", ""),
		mk("Interface", "ssh: capture interface on the server, e.g. br0", ""),
		mk("Rotation", "ssh: new pcap every …, how far processed data lags", "5m"),
	}}
}

func (f *serverForm) focus() tea.Cmd { return f.fields[f.active].input.Focus() }

func (f serverForm) update(m model, msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			m.form = nil
			return m, nil
		case "tab", "down":
			f.fields[f.active].input.Blur()
			f.active = (f.active + 1) % len(f.fields)
			m.form = &f
			return m, f.focus()
		case "shift+tab", "up":
			f.fields[f.active].input.Blur()
			f.active = (f.active + len(f.fields) - 1) % len(f.fields)
			m.form = &f
			return m, f.focus()
		case "enter":
			s, err := f.server()
			if err == nil {
				err = m.cfg.AddServer(s)
			}
			if err == nil {
				err = m.cfg.Save()
			}
			if err != nil {
				f.err = err.Error()
				m.form = &f
				return m, nil
			}
			m.form = nil
			m.servers.sel = len(m.cfg.Servers) - 1
			m.status, m.statusErr = "✓ added "+s.Name+" to "+m.cfg.Path(), false
			return m, tea.Batch(m.loadRuns(), m.loadInventory())
		}
	}
	var cmd tea.Cmd
	f.fields[f.active].input, cmd = f.fields[f.active].input.Update(msg)
	m.form = &f
	return m, cmd
}

func (f serverForm) server() (kit.Server, error) {
	v := func(i int) string { return strings.TrimSpace(f.fields[i].input.Value()) }
	return kit.Server{
		Name:       v(fieldName),
		Connection: kit.Connection{Type: v(fieldType), Target: v(fieldTarget)},
		Runs:       expandHome(v(fieldRuns)),
		Capture:    kit.Capture{Interface: v(fieldInterface), Rotate: v(fieldRotate)},
	}, nil
}

func (f serverForm) view() string {
	var b strings.Builder
	b.WriteString(styHeading.Render("New server") + "\n\n")
	for i, fl := range f.fields {
		cursor := "  "
		if i == f.active {
			cursor = styOK.Render("▸ ")
		}
		b.WriteString(fmt.Sprintf("%s%-15s %s\n", cursor, fl.label, fl.input.View()))
		if i == f.active {
			b.WriteString(styDim.Render("                  "+fl.help) + "\n")
		}
	}
	if f.err != "" {
		b.WriteString("\n" + styFail.Render(f.err))
	}
	return styBox.Render(b.String())
}

type renameForm struct {
	server, ip string
	input      textinput.Model
}

func newRenameForm(server, ip, current string) renameForm {
	in := textinput.New()
	in.Prompt = ""
	if current != ip {
		in.SetValue(current)
	}
	return renameForm{server: server, ip: ip, input: in}
}

func (f renameForm) update(m model, msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			m.rename = nil
			return m, nil
		case "enter":
			s, err := m.cfg.Server(f.server)
			if err == nil {
				s.NameHost(f.ip, strings.TrimSpace(f.input.Value()))
				err = m.cfg.Save()
			}
			m.rename = nil
			if err != nil {
				m.status, m.statusErr = "✗ name host: "+err.Error(), true
				return m, nil
			}
			m.status, m.statusErr = "✓ named "+f.ip, false
			return m, m.loadInventory()
		}
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	m.rename = &f
	return m, cmd
}

func (f renameForm) view() string {
	return styBox.Render(styHeading.Render("Name host "+f.ip) + " on " + f.server + "\n\n" + f.input.View())
}

func expandHome(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}
