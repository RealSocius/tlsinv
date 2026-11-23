package servers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

const (
	fieldName = iota
	fieldType
	fieldTarget
	fieldRuns
	fieldInterface
	fieldRotate
)

type formField struct {
	label string
	help  string
	input textinput.Model
}

// ServerForm adds a server to the config, one field per line.
type ServerForm struct {
	fields      []formField
	activeField int
	errorText   string
}

func NewServerForm() ServerForm {
	return ServerForm{fields: []formField{
		newFormField("Name", "how the server is shown, e.g. lab or hv-01", ""),
		newFormField("Connection", "local (a runs directory here) or ssh", server.ConnectionLocal),
		newFormField("SSH target", "host from ~/.ssh/config; empty for local", ""),
		newFormField("Runs directory", "where its runs live on the server, e.g. /var/lib/tlsinv/runs", ""),
		newFormField("Interface", "ssh: capture interface on the server, e.g. br0", ""),
		newFormField("Rotation", "ssh: new pcap every …, how far processed data lags", "5m"),
	}}
}

func newFormField(label, help, value string) formField {
	input := textinput.New()
	input.SetValue(value)
	input.Prompt = ""

	return formField{label: label, help: help, input: input}
}

func (form *ServerForm) FocusActiveField() tea.Cmd {
	return form.fields[form.activeField].input.Focus()
}

// Update moves between fields, saves on enter, cancels on esc and passes
// every other message to the active field.
func (form ServerForm) Update(
	message tea.Msg,
	config *server.Config,
	statusLine *component.StatusLine,
) (ServerForm, tea.Cmd, FormState) {
	if key, ok := message.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return form, nil, FormClosed
		case "tab", "down":
			command := form.moveField(1)
			return form, command, FormOpen
		case "shift+tab", "up":
			command := form.moveField(len(form.fields) - 1)
			return form, command, FormOpen
		case "enter":
			return form.save(config, statusLine)
		}
	}

	var command tea.Cmd
	form.fields[form.activeField].input, command = form.fields[form.activeField].input.Update(message)

	return form, command, FormOpen
}

// moveField focuses the field by fields further down, wrapping around.
func (form *ServerForm) moveField(by int) tea.Cmd {
	form.fields[form.activeField].input.Blur()
	form.activeField = (form.activeField + by) % len(form.fields)

	return form.FocusActiveField()
}

// save adds the entered server to the config, or keeps the form open with
// the error.
func (form ServerForm) save(config *server.Config, statusLine *component.StatusLine) (ServerForm, tea.Cmd, FormState) {
	entered := form.enteredServer()
	err := config.AddServer(entered)
	if err == nil {
		err = config.Save()
	}
	if err != nil {
		form.errorText = err.Error()
		return form, nil, FormOpen
	}

	statusLine.Report("✓ added " + entered.Name + " to " + config.Path())

	return form, nil, FormSaved
}

func (form ServerForm) enteredServer() server.Server {
	return server.Server{
		Name:       form.value(fieldName),
		Connection: server.Connection{Type: form.value(fieldType), Target: form.value(fieldTarget)},
		Runs:       expandHome(form.value(fieldRuns)),
		Capture:    server.Capture{Interface: form.value(fieldInterface), Rotate: form.value(fieldRotate)},
	}
}

func (form ServerForm) value(field int) string {
	return strings.TrimSpace(form.fields[field].input.Value())
}

func (form ServerForm) View() string {
	var rendered strings.Builder
	rendered.WriteString(draw.Heading.Render("New server") + "\n\n")
	for i, field := range form.fields {
		cursor := "  "
		if i == form.activeField {
			cursor = draw.OK.Render("▸ ")
		}
		fmt.Fprintf(&rendered, "%s%-15s %s\n", cursor, field.label, field.input.View())
		if i == form.activeField {
			rendered.WriteString(draw.Dim.Render("                  "+field.help) + "\n")
		}
	}

	if form.errorText != "" {
		rendered.WriteString("\n" + draw.Fail.Render(form.errorText))
	}

	return draw.Box.Render(rendered.String())
}

func expandHome(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}

	return path
}
