package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// pane is one column of a lazygit-style layout: a titled list with a
// selection, or free text when sel is negative.
type pane struct {
	title string
	rows  []string
	sel   int
}

// panelWidths splits the width 22/40/38 for three panes.
func panelWidths(width int) [3]int {
	a := max(18, width*22/100)
	b := max(24, width*40/100)
	return [3]int{a, b, max(20, width-a-b)}
}

func renderPanes(panes [3]pane, focus, width, height int) string {
	widths := panelWidths(width)
	cols := make([]string, 3)
	for i, p := range panes {
		inner := widths[i] - 4
		visible := max(1, height-2)
		start := 0
		if p.sel >= visible {
			start = p.sel - visible + 1
		}
		var lines []string
		for r := start; r < len(p.rows) && len(lines) < visible; r++ {
			line := truncate(p.rows[r], inner)
			if r == p.sel && i == focus {
				line = stySelected.Render(padRight(line, inner))
			} else if r == p.sel {
				line = styHeading.Render(padRight(line, inner))
			}
			lines = append(lines, line)
		}
		for len(lines) < visible {
			lines = append(lines, "")
		}
		border := colMuted
		if i == focus {
			border = colAccent
		}
		edge := lipgloss.NewStyle().Foreground(border)
		title := " " + p.title + " "
		if i == focus {
			title = styOK.Render(title)
		}
		fill := max(0, widths[i]-3-lipgloss.Width(title))
		top := edge.Render("╭─") + title + edge.Render(strings.Repeat("─", fill)+"╮")
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderTop(false).BorderForeground(border).
			Width(widths[i]).Padding(0, 1).Render(strings.Join(lines, "\n"))
		cols[i] = top + "\n" + box
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cols...)
}
