package component

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

type tickDelivery struct{ message tea.Msg }

// Tick delivers message once interval has passed.
func Tick(interval time.Duration, message tea.Msg) tea.Cmd {
	return tea.Tick(interval, tickDelivery{message}.deliver)
}

func (delivery tickDelivery) deliver(time.Time) tea.Msg {
	return delivery.message
}
