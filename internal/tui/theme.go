package tui

import "charm.land/lipgloss/v2"

// Mid-tone colours that stay readable on dark and light terminals alike.
var (
	colAccent = lipgloss.Color("#3FA58A")
	colMuted  = lipgloss.Color("#8A948F")
	colFail   = lipgloss.Color("#D9693C")
	colWarn   = lipgloss.Color("#C9A227")
	colSelect = lipgloss.Color("#2F4F46")

	styTitle     = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styTabActive = lipgloss.NewStyle().Bold(true).Underline(true)
	styTab       = lipgloss.NewStyle().Foreground(colMuted)
	styDim       = lipgloss.NewStyle().Foreground(colMuted)
	styOK        = lipgloss.NewStyle().Foreground(colAccent)
	styFail      = lipgloss.NewStyle().Foreground(colFail)
	styWarn      = lipgloss.NewStyle().Foreground(colWarn)
	stySelected  = lipgloss.NewStyle().Background(colSelect).Bold(true)
	styBox       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colMuted).Padding(0, 1)
	styHeading   = lipgloss.NewStyle().Bold(true)
)

func mark(done bool) string {
	if done {
		return styOK.Render("✓")
	}
	return styDim.Render("·")
}
