// Package draw holds the rendering primitives of the terminal UI: the theme,
// text fitting and the three-pane layout. It knows nothing about tabs or state.
package draw

import "charm.land/lipgloss/v2"

// Mid-tone colours that stay readable on dark and light terminals alike.
var (
	accent    = lipgloss.Color("#3FA58A")
	muted     = lipgloss.Color("#8A948F")
	failure   = lipgloss.Color("#D9693C")
	warning   = lipgloss.Color("#C9A227")
	selection = lipgloss.Color("#2F4F46")
)

var (
	Title     = lipgloss.NewStyle().Bold(true).Foreground(accent)
	TabActive = lipgloss.NewStyle().Bold(true).Underline(true)
	Tab       = lipgloss.NewStyle().Foreground(muted)
	Dim       = lipgloss.NewStyle().Foreground(muted)
	OK        = lipgloss.NewStyle().Foreground(accent)
	Fail      = lipgloss.NewStyle().Foreground(failure)
	Warn      = lipgloss.NewStyle().Foreground(warning)
	Selected  = lipgloss.NewStyle().Background(selection).Bold(true)
	Box       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(muted).Padding(0, 1)
	Heading   = lipgloss.NewStyle().Bold(true)
)
