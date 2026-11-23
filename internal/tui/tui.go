// Package tui is the terminal front end of tlsinv. It only displays and
// dispatches; the work happens in the other internal packages.
//
// Packages:
//   - app: the root model; it composes the tabs, routes keys and messages
//     to them and draws the frame: header, status line, hints, help.
//   - servers, inventory, livetab, topomap: one tab each, with its own state,
//     keys and view; servers also holds the forms that change the config.
//   - component: what the tabs share: cursor and pane keys, the status line
//     and the rows describing one connection.
//   - draw: theme, text fitting and the pane layout, free of state.
package tui

import "github.com/RealSocius/tlsinv/internal/tui/app"

// Run starts the terminal UI and returns when the user quits.
func Run() error {
	return app.Run()
}
