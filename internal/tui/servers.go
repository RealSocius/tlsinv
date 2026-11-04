package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/RealSocius/tlsinv/kit"
)

type serversView struct {
	sel        int
	runSel     int
	runsPane   bool
	runs       []kit.RunInfo
	runsErr    error
	confirmDel bool
}

type runsMsg struct {
	runs []kit.RunInfo
	err  error
}

func (m model) selectedServer() *kit.Server {
	if len(m.cfg.Servers) == 0 {
		return nil
	}
	return &m.cfg.Servers[min(m.servers.sel, len(m.cfg.Servers)-1)]
}

func (m model) loadRuns() tea.Cmd {
	s := m.selectedServer()
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		runs, err := kit.Runs(s)
		return runsMsg{runs, err}
	}
}

func (v *serversView) clampRun() {
	v.runSel = max(0, min(v.runSel, len(v.runs)-1))
}

var stepKeys = map[string]kit.Step{"p": kit.StepProcess, "l": kit.StepLabel, "v": kit.StepVerify, "i": kit.StepIntegrity}

func (v serversView) key(m model, key string) (tea.Model, tea.Cmd) {
	if key != "d" {
		m.servers.confirmDel = false
	}
	switch key {
	case "up", "k":
		if m.servers.runsPane {
			m.servers.runSel = max(0, m.servers.runSel-1)
			return m.explainRun(), nil
		}
		m.servers.sel = max(0, m.servers.sel-1)
		m.servers.runSel = 0
		return m, m.loadRuns()
	case "down", "j":
		if m.servers.runsPane {
			m.servers.runSel = min(len(m.servers.runs)-1, m.servers.runSel+1)
			return m.explainRun(), nil
		}
		m.servers.sel = min(len(m.cfg.Servers)-1, m.servers.sel+1)
		m.servers.runSel = 0
		return m, m.loadRuns()
	case "right":
		m.servers.runsPane = len(m.servers.runs) > 0
		return m.explainRun(), nil
	case "left":
		m.servers.runsPane = false
		return m, nil
	case "t", "D", "s", "x", "y":
		return m.serverAction(key)
	case "n":
		f := newServerForm()
		m.form = &f
		return m, f.focus()
	case "d":
		s := m.selectedServer()
		if s == nil {
			return m, nil
		}
		if !m.servers.confirmDel {
			m.servers.confirmDel = true
			m.status, m.statusErr = "press d again to remove "+s.Name+" from the config (its runs stay on disk)", false
			return m, nil
		}
		m.cfg.Servers = append(m.cfg.Servers[:m.servers.sel], m.cfg.Servers[m.servers.sel+1:]...)
		m.servers.sel, m.servers.confirmDel = max(0, m.servers.sel-1), false
		if err := m.cfg.Save(); err != nil {
			m.status, m.statusErr = "✗ save config: "+err.Error(), true
			return m, nil
		}
		m.status, m.statusErr = "✓ removed "+s.Name, false
		return m, tea.Batch(m.loadRuns(), m.loadInventory())
	case "a":
		return m.runSteps(kit.Steps)
	}
	if step, ok := stepKeys[key]; ok {
		return m.runSteps([]kit.Step{step})
	}
	return m, nil
}

func (m model) runSteps(steps []kit.Step) (tea.Model, tea.Cmd) {
	s := m.selectedServer()
	if s == nil || len(m.servers.runs) == 0 {
		m.status, m.statusErr = "select a server with runs first", true
		return m, nil
	}
	r := m.servers.runs[m.servers.runSel].Run
	var names []string
	for _, st := range steps {
		names = append(names, string(st))
	}
	label := strings.Join(names, " + ") + " " + r.ID()
	cmd := m.start(label, func() tea.Msg {
		var all strings.Builder
		var summaries []string
		for _, st := range steps {
			out, err := kit.RunStep(m.cfg, s, r, st)
			fmt.Fprintf(&all, "── %s\n%s", st, out)
			if err != nil {
				return doneMsg{label: string(st) + " " + r.ID(), output: all.String(), err: fmt.Errorf("%w (o shows the output)", err), reload: true}
			}
			summary, err := kit.Summary(r, st)
			if err != nil {
				return doneMsg{label: string(st) + " " + r.ID(), output: all.String(), err: err, reload: true}
			}
			summaries = append(summaries, string(st)+": "+summary)
		}
		return doneMsg{label: r.ID(), output: all.String(), summary: strings.Join(summaries, " │ "), reload: true}
	})
	return m, cmd
}

func (v serversView) view(m model, width, height int) string {
	if len(m.cfg.Servers) == 0 {
		return styDim.Render("No servers configured. Press n to add one.\n\nA local server reads a runs directory on this machine, for example\nthe lab's master-thesis/data/runs. Remote servers over ssh come next.")
	}
	leftWidth := min(34, width/3)
	var left strings.Builder
	left.WriteString(styHeading.Render("SERVERS") + "\n")
	for i, s := range m.cfg.Servers {
		conn := s.Connection.Type
		if s.Connection.Target != "" {
			conn += " " + s.Connection.Target
		}
		line := truncate(fmt.Sprintf("%-14s %s", s.Name, conn), leftWidth-2)
		if i == v.sel {
			if v.runsPane {
				line = styHeading.Render("▸ " + line)
			} else {
				line = stySelected.Render("▸ " + line)
			}
		} else {
			line = "  " + line
		}
		left.WriteString(line + "\n")
	}

	var right strings.Builder
	right.WriteString(styHeading.Render("RUNS") + strings.Repeat(" ", 42) + styDim.Render("process label verify integrity") + "\n")
	switch {
	case v.runsErr != nil:
		right.WriteString(styFail.Render(v.runsErr.Error()))
	case len(v.runs) == 0:
		right.WriteString(styDim.Render("no runs in " + m.selectedServer().Runs))
	default:
		for i, r := range v.runs {
			line := fmt.Sprintf("%-18s %-5s %s %3d pcaps   %s       %s     %s        %s",
				r.ID(), r.Profile(), padRight(stateText(r.State), 13), r.Pcaps,
				mark(r.Done[kit.StepProcess]), mark(r.Done[kit.StepLabel]), mark(r.Done[kit.StepVerify]), mark(r.Done[kit.StepIntegrity]))
			if i == v.runSel && v.runsPane {
				line = stySelected.Render("▸ ") + line
			} else {
				line = "  " + line
			}
			right.WriteString(line + "\n")
			if i >= height-3 {
				break
			}
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(leftWidth).Render(left.String()),
		lipgloss.NewStyle().Width(width-leftWidth).Render(right.String()))
}

func stateText(s kit.RunState) string {
	switch s {
	case kit.StateRecording:
		return styOK.Render("● recording")
	case kit.StateAborted:
		return styFail.Render("✗ aborted")
	default:
		return styDim.Render("sealed")
	}
}

// explainRun puts what the user must know about the selected run into the
// status line: why it was aborted, or that it is still being written.
func (m model) explainRun() model {
	if len(m.servers.runs) == 0 {
		return m
	}
	switch r := m.servers.runs[m.servers.runSel]; r.State {
	case kit.StateAborted:
		m.status, m.statusErr = "aborted: "+r.Aborted, true
	case kit.StateRecording:
		m.status, m.statusErr = "still recording: steps use only the completed pcaps; watch it on the Live tab", false
	default:
		m.status, m.statusErr = "", false
	}
	return m
}

// serverAction runs a control command against the selected ssh server.
func (m model) serverAction(key string) (tea.Model, tea.Cmd) {
	s := m.selectedServer()
	if s == nil {
		return m, nil
	}
	if s.Connection.Type != "ssh" {
		m.status, m.statusErr = s.Name+" is local: test, deploy, start, stop and sync are for ssh servers", true
		return m, nil
	}
	label := map[string]string{"t": "test", "D": "deploy", "s": "start", "x": "stop", "y": "sync"}[key] + " " + s.Name
	cmd := m.start(label, func() tea.Msg {
		var out strings.Builder
		var err error
		summary := ""
		switch key {
		case "t":
			var checks []kit.Check
			checks, err = kit.Test(s)
			failed := 0
			for _, c := range checks {
				mark := "ok  "
				if !c.OK {
					mark, failed = "FAIL", failed+1
				}
				fmt.Fprintf(&out, "%s %-24s %s\n", mark, c.Name, c.Detail)
			}
			summary = fmt.Sprintf("%d of %d checks ok (o shows them)", len(checks)-failed, len(checks))
			if err == nil && failed > 0 {
				err = fmt.Errorf("%d checks failed (o shows them)", failed)
			}
		case "D":
			var binary string
			if binary, err = kit.LinuxBinary(); err == nil {
				err = kit.Deploy(s, binary, &out)
			}
			summary = "deployed"
		case "s":
			var res string
			res, err = kit.Start(s)
			summary = res
		case "x":
			err = kit.Stop(s)
			summary = "sensor stopped"
		case "y":
			err = kit.Sync(m.cfg, s, &out)
			summary = lastLineOf(out.String())
		}
		return doneMsg{label: label, output: out.String(), summary: summary, err: err, reload: true}
	})
	return m, cmd
}

func lastLineOf(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
