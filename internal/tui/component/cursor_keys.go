// Package component holds what the tabs of the terminal UI share.
package component

// The panes of draw.Panes, left to right.
const (
	ListPane = iota
	ItemPane
	DetailPane
)

// CursorStep is the direction of a cursor key: -1 for ↑ or k, 1 for ↓ or j.
func CursorStep(key string) int {
	if key == "up" || key == "k" {
		return -1
	}

	return 1
}

// StepCursor moves index by one row, stopping at the first row going up and
// at the last of count rows going down.
func StepCursor(index, by, count int) int {
	if by < 0 {
		return max(0, index+by)
	}

	return min(count-1, index+by)
}

// PaneAfterKey is the pane focused after a pane key.
//
// Keys:
//   - ←, h, esc and →, l, enter: one pane to the left or right.
//   - 1, 2, 3: that pane.
func PaneAfterKey(focusedPane int, key string) int {
	switch key {
	case "left", "h", "esc":
		return max(ListPane, focusedPane-1)
	case "right", "l", "enter":
		return min(DetailPane, focusedPane+1)
	}

	return int(key[0] - '1')
}
