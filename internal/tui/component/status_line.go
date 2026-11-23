package component

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/RealSocius/tlsinv/internal/tui/draw"
)

// StatusLine is the line under every tab: the last report, or the long
// operation running, at most one at a time.
type StatusLine struct {
	spinner       spinner.Model
	busyLabel     string
	status        string
	statusIsError bool
}

// OperationDoneMsg ends a long operation started with StatusLine.Start.
//
// Fields:
//   - CommandOutput: what the operation printed, shown with o.
//   - Reload: read runs and inventory again, as the operation changed them.
type OperationDoneMsg struct {
	Label         string
	CommandOutput string
	Summary       string
	Err           error
	Reload        bool
}

func NewStatusLine() StatusLine {
	busySpinner := spinner.New()
	busySpinner.Spinner = spinner.Dot

	return StatusLine{spinner: busySpinner}
}

// Start marks a long operation as running and returns its command.
func (statusLine *StatusLine) Start(label string, command tea.Cmd) tea.Cmd {
	if statusLine.busyLabel != "" {
		statusLine.ReportError("busy with " + statusLine.busyLabel + ", wait for it to finish")
		return nil
	}

	statusLine.busyLabel = label

	return tea.Batch(command, statusLine.spinner.Tick)
}

// Finish ends the running operation and reports how it went.
func (statusLine *StatusLine) Finish(done OperationDoneMsg) {
	statusLine.busyLabel = ""
	if done.Err != nil {
		statusLine.ReportError("✗ " + done.Label + ": " + done.Err.Error())
	} else {
		statusLine.Report("✓ " + done.Label + "  " + done.Summary)
	}
}

func (statusLine *StatusLine) Report(status string) {
	statusLine.status, statusLine.statusIsError = status, false
}

func (statusLine *StatusLine) ReportError(status string) {
	statusLine.status, statusLine.statusIsError = status, true
}

// ReplaceStatus sets the status and keeps whether it shows as an error.
func (statusLine *StatusLine) ReplaceStatus(status string) {
	statusLine.status = status
}

func (statusLine StatusLine) Tick() tea.Msg {
	return statusLine.spinner.Tick()
}

func (statusLine *StatusLine) Spin(message spinner.TickMsg) tea.Cmd {
	var command tea.Cmd
	statusLine.spinner, command = statusLine.spinner.Update(message)

	return command
}

func (statusLine StatusLine) View(width int) string {
	if statusLine.busyLabel != "" {
		return statusLine.spinner.View() + " " + statusLine.busyLabel + " …"
	}
	if statusLine.statusIsError {
		return draw.Fail.Render(draw.Truncate(statusLine.status, width))
	}

	return draw.Truncate(statusLine.status, width)
}
