package servers

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/server"
	"github.com/RealSocius/tlsinv/internal/tui/component"
	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

// HostNameForm names one host of a server; an empty name removes it.
type HostNameForm struct {
	serverName string
	ip         string
	input      textinput.Model
}

// NewHostNameForm starts empty when the host has no name yet, that is when
// its current name is its address.
func NewHostNameForm(serverName, ip, current string) HostNameForm {
	input := textinput.New()
	input.Prompt = ""
	if current != ip {
		input.SetValue(current)
	}

	return HostNameForm{serverName: serverName, ip: ip, input: input}
}

func (form *HostNameForm) Focus() tea.Cmd {
	return form.input.Focus()
}

// Update saves on enter, cancels on esc and passes every other message to
// the input.
func (form HostNameForm) Update(
	message tea.Msg,
	config *server.Config,
	statusLine *component.StatusLine,
) (HostNameForm, tea.Cmd, FormState) {
	if key, ok := message.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return form, nil, FormClosed
		case "enter":
			return form, nil, form.save(config, statusLine)
		}
	}

	var command tea.Cmd
	form.input, command = form.input.Update(message)

	return form, command, FormOpen
}

// save names the host and closes the form, also when saving fails.
func (form HostNameForm) save(config *server.Config, statusLine *component.StatusLine) FormState {
	owner, err := config.Server(form.serverName)
	if err == nil {
		owner.NameHost(form.ip, strings.TrimSpace(form.input.Value()))
		err = config.Save()
	}

	if err != nil {
		statusLine.ReportError("✗ name host: " + err.Error())
		return FormClosed
	}

	statusLine.Report("✓ named " + form.ip)

	return FormSaved
}

func (form HostNameForm) View() string {
	return draw.Box.Render(draw.Heading.Render("Name host "+form.ip) + " on " + form.serverName + "\n\n" + form.input.View())
}
