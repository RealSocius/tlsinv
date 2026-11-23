package draw

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// Fit cuts or pads a block to exactly height lines.
func Fit(block string, height int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > height && height > 0 {
		lines = lines[:height]
	}

	for len(lines) < height {
		lines = append(lines, "")
	}

	return strings.Join(lines, "\n")
}

// Truncate shortens a styled string to width cells, ending in "…".
func Truncate(styled string, width int) string {
	if width <= 1 || lipgloss.Width(styled) <= width {
		return styled
	}

	runes := []rune(styled)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > width-1 {
		runes = runes[:len(runes)-1]
	}

	return string(runes) + "…"
}

// PadRight fills a styled string with spaces to width cells, or truncates it.
func PadRight(styled string, width int) string {
	if gap := width - lipgloss.Width(styled); gap > 0 {
		return styled + strings.Repeat(" ", gap)
	}

	return Truncate(styled, width)
}

// Ago is how long ago moment was, in the largest whole unit.
func Ago(moment time.Time) string {
	elapsed := time.Since(moment)
	switch {
	case elapsed < time.Minute:
		return "just now"
	case elapsed < time.Hour:
		return fmt.Sprintf("%dm ago", int(elapsed.Minutes()))
	case elapsed < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(elapsed.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(elapsed.Hours()/24))
	}
}

// Count is amount followed by word, with an "s" unless amount is one.
func Count(amount int, word string) string {
	if amount == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", amount, word)
}

// Wrap breaks plain text into lines of at most width bytes at spaces.
func Wrap(text string, width int) []string {
	var lines []string
	current := ""
	for _, word := range strings.Fields(text) {
		if current != "" && len(current)+1+len(word) > width {
			lines, current = append(lines, current), ""
		}
		if current != "" {
			current += " "
		}
		current += word
	}

	return append(lines, current)
}
