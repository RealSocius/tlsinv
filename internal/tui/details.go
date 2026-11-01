package tui

import (
	"fmt"
	"strings"

	"github.com/RealSocius/tlsinv/kit"
)

type detailsView struct {
	of     row
	rows   []kit.Handshake
	err    error
	scroll int
}

type handshakesMsg struct {
	rows []kit.Handshake
	err  error
}

func newDetails(of row) detailsView { return detailsView{of: of} }

func (d *detailsView) key(key string) {
	switch key {
	case "up", "k":
		d.scroll = max(0, d.scroll-1)
	case "down", "j":
		d.scroll = min(max(0, len(d.rows)-1), d.scroll+1)
	}
}

func (d detailsView) view(width, height int) string {
	var b strings.Builder
	title := d.of.host.Name
	if title != d.of.host.IP {
		title += " (" + d.of.host.IP + ")"
	}
	b.WriteString(styHeading.Render(title) + "  " + styDim.Render("on "+d.of.server) + "\n")
	if d.of.kind == rowService {
		s := d.of.service
		process := "unknown (only lab runs have an oracle)"
		switch {
		case len(s.Labels) > 1:
			process = styWarn.Render(describeAll(s.Labels)) + styDim.Render("  ← one fingerprint, several processes: the fingerprint alone cannot tell them apart")
		case len(s.Labels) == 1:
			process = styOK.Render(describeAll(s.Labels))
		}
		b.WriteString(fmt.Sprintf("process      %s\n", process))
		b.WriteString(fmt.Sprintf("fingerprint  %s\n", s.JA4))
		b.WriteString(styDim.Render(fmt.Sprintf("             %s %s, SNI sent: %t, cipher-suite hash %s (equal hash = same TLS library)",
			s.Client.Protocol, s.Client, s.Client.SNI, s.Client.CipherHash)) + "\n")
		b.WriteString(fmt.Sprintf("seen         %d handshakes · first %s · last %s (UTC)\n", s.Handshakes, s.First.Format("2006-01-02 15:04"), s.Last.Format("2006-01-02 15:04")))
	} else {
		b.WriteString(styDim.Render(fmt.Sprintf("%d services", len(d.of.host.Services))) + "\n")
	}
	b.WriteString("\n")
	switch {
	case d.err != nil:
		b.WriteString(styFail.Render(d.err.Error()))
		return b.String()
	case d.rows == nil:
		b.WriteString(styDim.Render("loading handshakes …"))
		return b.String()
	}
	b.WriteString(styDim.Render(fmt.Sprintf("%-19s %-15s %5s %-30s %-7s %-26s %s", "TIME (UTC)", "DESTINATION", "PORT", "SNI", "TLS", "JA4S", "PROCESS")) + "\n")
	for i := d.scroll; i < len(d.rows) && i-d.scroll < height-6; i++ {
		h := d.rows[i]
		b.WriteString(truncate(fmt.Sprintf("%-19s %-15s %5d %-30s %-7s %-26s %s",
			h.Time.Format("2006-01-02 15:04:05"), h.Dst, h.Port, truncate(h.SNI, 30), h.TLS, truncate(h.JA4S, 26), h.Label), width) + "\n")
	}
	if len(d.rows) == 500 {
		b.WriteString(styDim.Render("showing the newest 500"))
	}
	return b.String()
}
