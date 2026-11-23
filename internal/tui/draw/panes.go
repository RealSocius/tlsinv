package draw

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Pane is one column of a lazygit-style layout: a titled list with a
// selection, or free text when Selected is negative.
type Pane struct {
	Title    string
	Rows     []string
	Selected int
}

// PaneWidths splits width into the three columns of Panes.
func PaneWidths(width int) [3]int {
	first := max(18, width*22/100)
	second := max(24, width*40/100)

	return [3]int{first, second, max(20, width-first-second)}
}

// Panes draws three panes side by side; the focused one has the accent border.
func Panes(panes [3]Pane, focus, width, height int) string {
	widths := PaneWidths(width)
	columns := make([]string, 3)
	for i, pane := range panes {
		columns[i] = paneColumn(pane, i == focus, widths[i], height)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}

// paneColumn draws one pane in its rounded frame, the title in the top
// border.
func paneColumn(pane Pane, focused bool, width, height int) string {
	border := muted
	if focused {
		border = accent
	}

	edge := lipgloss.NewStyle().Foreground(border)
	title := " " + pane.Title + " "
	if focused {
		title = OK.Render(title)
	}
	fill := max(0, width-3-lipgloss.Width(title))
	top := edge.Render("╭─") + title + edge.Render(strings.Repeat("─", fill)+"╮")
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderTop(false).
		BorderForeground(border).
		Width(width).
		Padding(0, 1).
		Render(strings.Join(visibleRows(pane, focused, width-4, max(1, height-2)), "\n"))

	return top + "\n" + box
}

// visibleRows are the rows that fit, scrolled so the selected row stays
// visible and padded to exactly visible lines.
func visibleRows(pane Pane, focused bool, inner, visible int) []string {
	start := 0
	if pane.Selected >= visible {
		start = pane.Selected - visible + 1
	}

	var lines []string
	for row := start; row < len(pane.Rows) && len(lines) < visible; row++ {
		rendered := Truncate(pane.Rows[row], inner)
		if row == pane.Selected && focused {
			rendered = Selected.Render(PadRight(rendered, inner))
		} else if row == pane.Selected {
			rendered = Heading.Render(PadRight(rendered, inner))
		}
		lines = append(lines, rendered)
	}
	for len(lines) < visible {
		lines = append(lines, "")
	}

	return lines
}
