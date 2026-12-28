package main

import (
	"fmt"
	"strings"
	"time"

	"rhctl/internal/hostctl"

	tea "github.com/charmbracelet/bubbletea"
)

// tui.go is the terminal view: a Bubble Tea program over the hostctl.State
// consent machine. Plain text panels only (ticket 12 decision: Bubble Tea,
// no lipgloss styling).

// runTUI starts the Bubble Tea program over the shared state.
func runTUI(s *hostctl.State) error {
	_, err := tea.NewProgram(newModel(s), tea.WithAltScreen()).Run()
	return err
}

// tickMsg drives periodic re-render so state changes (requests arriving,
// connection dropping) show up without user input.
type tickMsg struct{}

// errMsg wraps an operation error for display.
type errMsg struct{ err error }

// model is the TUI's view-model over the shared core.
type model struct {
	state *hostctl.State
	sel   int // index into Pending() of the request under the cursor
	err   error
}

func newModel(state *hostctl.State) model {
	return model{state: state}
}

func (m model) Init() tea.Cmd {
	return tick()
}

func tickUnit(t time.Time) tea.Msg { return tickMsg{} }

func tick() tea.Cmd {
	return tea.Tick(time.Second, tickUnit)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.state.Disconnect()
			return m, tea.Quit
		case "c":
			if !m.state.Connected() {
				go func() { _ = m.state.Connect() }()
			}
		case "d":
			m.state.Disconnect()
		case "up", "k":
			if m.sel > 0 {
				m.sel--
			}
		case "down", "j":
			if m.sel < len(m.state.Pending())-1 {
				m.sel++
			}
		case "a", "A":
			if reqs := m.state.Pending(); m.sel < len(reqs) {
				if err := m.state.Answer(reqs[m.sel].Session, true); err != nil {
					m.err = err
				}
				m.clampSel()
			}
		case "n", "N":
			if reqs := m.state.Pending(); m.sel < len(reqs) {
				if err := m.state.Answer(reqs[m.sel].Session, false); err != nil {
					m.err = err
				}
				m.clampSel()
			}
		}
	case tickMsg:
		m.clampSel()
		return m, tick()
	case errMsg:
		m.err = msg.err
	}
	return m, nil
}

// clampSel keeps the cursor inside the pending list after answers arrive
// or entries vanish.
func (m *model) clampSel() {
	if n := len(m.state.Pending()); m.sel >= n {
		m.sel = n - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString("rhctl — consent-driven remote support\n\n")

	status := "disconnected"
	if m.state.Connected() {
		status = "connected"
	}
	b.WriteString("Connection: " + status + "\n\n")

	if reqs := m.state.Pending(); len(reqs) > 0 {
		b.WriteString("Pending requests (cursor shown with >):")
		if m.state.Overflow() {
			b.WriteString("\n!! request overflow: some earlier requests were elided !!")
		}
		for i, p := range reqs {
			cursor := " "
			if i == m.sel {
				cursor = ">"
			}
			fmt.Fprintf(&b, "\n%s [%d] agent %s requests a shell (session %s)", cursor, i+1, p.Agent, p.Session)
		}
		b.WriteString("\n\nup/down: select   a: approve   n: deny\n")
	} else {
		b.WriteString("No pending requests.\n")
	}

	b.WriteString("\nKeys: c connect · d disconnect · up/down select · a approve · n deny · q quit\n")
	if m.err != nil {
		fmt.Fprintf(&b, "\nLast error: %v\n", m.err)
	}
	return b.String()
}
