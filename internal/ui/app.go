package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/Ngbcoder/gobuild/internal/runner"
)

var (
	appStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1)
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	paneStyle   = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(0, 1)
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	passStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	failStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	runStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
)

// Init is the Bubble Tea startup hook.
func (m Model) Init() tea.Cmd {
	return nil
}

func waitForMsg(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// Update handles UI events and window resize messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		sidebarWidth := m.Width / 3
		logsWidth := m.Width - sidebarWidth - 6
		if logsWidth < 20 {
			logsWidth = 20
		}
		vpHeight := m.Height - 6
		if vpHeight < 4 {
			vpHeight = 4
		}
		if !m.Ready {
			m.Viewport = viewport.New(logsWidth, vpHeight)
			m.Ready = true
		} else {
			m.Viewport.Width = logsWidth
			m.Viewport.Height = vpHeight
		}
		m.Viewport.SetContent(m.LogBuf)
		return m, nil

	case tea.KeyMsg:
		// Global quit
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			if m.Runner != nil {
				m.Runner.Cancel()
			}
			return m, tea.Quit
		}

		// Manual viewport scrolling always allowed
		switch msg.String() {
		case "up", "down", "pgup", "pgdown", "home", "end":
			var cmd tea.Cmd
			m.Viewport, cmd = m.Viewport.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "b":
			if m.Running {
				return m, nil
			}
			m.LastCmd = []string{"go", "build", "./..."}
			return m.startTask(m.LastCmd...)
		case "t":
			if m.Running {
				return m, nil
			}
			m.LastCmd = []string{"go", "test", "-v", "./..."}
			return m.startTask(m.LastCmd...)
		case "k":
			if m.Runner != nil && m.Running {
				m.Runner.Cancel()
			}
			return m, nil
		case "r":
			if m.Running {
				if m.Runner != nil {
					m.Runner.Cancel()
				}
				// fall through to rerun after cancel signal; small delay not handled, just rerun
			}
			if len(m.LastCmd) == 0 {
				m.LastCmd = []string{"go", "test", "-v", "./..."}
			}
			return m.startTask(m.LastCmd...)
		case "tab", "shift+tab":
			switch m.ActiveView {
			case DashboardView:
				m.ActiveView = LogsView
			case LogsView:
				m.ActiveView = DashboardView
			default:
				m.ActiveView = DashboardView
			}
			return m, nil
		}

	case LogChunkMsg:
		line := msg.Text
		m.LogBuf += line + "\n"
		m.Viewport.SetContent(m.LogBuf)
		if m.AutoScroll && m.Viewport.AtBottom() {
			m.Viewport.GotoBottom()
		}
		if m.MsgCh != nil {
			return m, waitForMsg(m.MsgCh)
		}
		return m, nil

	case TaskStartedMsg:
		m.LogBuf = ""
		m.Viewport.SetContent(m.LogBuf)
		if m.MsgCh != nil {
			return m, waitForMsg(m.MsgCh)
		}
		return m, nil

	case TaskFinishedMsg:
		m.Running = false
		m.LastDuration = msg.Duration
		if msg.Err != nil || msg.ExitCode != 0 {
			m.Status = "FAILED"
		} else {
			m.Status = "PASSED"
		}
		summary := fmt.Sprintf("\n--- finished in %s (exit %d) ---", msg.Duration.Round(time.Millisecond), msg.ExitCode)
		if msg.Err != nil {
			summary = fmt.Sprintf("\n--- failed: %v (exit %d) ---", msg.Err, msg.ExitCode)
		}
		m.LogBuf += summary + "\n"
		m.Viewport.SetContent(m.LogBuf)
		m.Viewport.GotoBottom()
		m.MsgCh = nil
		return m, nil
	}

	// Route other messages to viewport
	var cmd tea.Cmd
	m.Viewport, cmd = m.Viewport.Update(msg)
	return m, cmd
}

func (m *Model) startTask(args ...string) (Model, tea.Cmd) {
	r := runner.NewTaskRunner(context.Background())
	m.Runner = r
	m.Running = true
	m.Status = "RUNNING..."
	m.LogBuf = ""
	if m.Ready {
		m.Viewport.SetContent(m.LogBuf)
	}

	ch := make(chan tea.Msg, 256)
	m.MsgCh = ch

	go func() {
		lineCh, resultCh, err := r.Start(args[0], args[1:]...)
		if err != nil {
			ch <- TaskFinishedMsg{Err: err, ExitCode: -1}
			close(ch)
			return
		}
		ch <- TaskStartedMsg{}
		for {
			select {
			case line, ok := <-lineCh:
				if !ok {
					lineCh = nil
					continue
				}
				ch <- LogChunkMsg{Text: line.Text, IsErr: line.IsErr}
			case res := <-resultCh:
				ch <- TaskFinishedMsg{Err: res.Err, Duration: res.Duration, ExitCode: res.ExitCode}
				close(ch)
				return
			}
		}
	}()

	return *m, tea.Batch(waitForMsg(ch))
}

// View renders the dashboard shell for the TUI.
func (m Model) View() string {
	if m.Width == 0 {
		m.Width = 80
	}
	if m.Height == 0 {
		m.Height = 24
	}

	sidebarWidth := m.Width / 3
	logsWidth := m.Width - sidebarWidth - 6
	if logsWidth < 20 {
		logsWidth = 20
	}

	statusColor := statusStyle
	statusText := m.Status
	switch m.Status {
	case "PASSED":
		statusColor = passStyle
	case "FAILED":
		statusColor = failStyle
	case "RUNNING...":
		statusColor = runStyle
	}

	sidebar := paneStyle.Width(sidebarWidth).Render("Projects\n• demo-go\n• demo-rust\n• demo-node\n\nStatus: " + statusColor.Render(statusText))
	var logsContent string
	if m.Ready {
		logsContent = m.Viewport.View()
	} else {
		logsContent = "Logs\nBuild output appears here.\nReady for the next task."
	}
	logs := paneStyle.Width(logsWidth).Render(logsContent)
	header := headerStyle.Render("Gobuild")
	layout := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, logs)
	statusBar := statusStyle.Render("[b] Build  [t] Test  [r] Rerun  [k] Kill  [Tab] Focus  [q] Quit")
	if m.LastDuration > 0 {
		statusBar += statusStyle.Render(fmt.Sprintf("   last: %s", m.LastDuration.Round(time.Millisecond)))
	}
	body := fmt.Sprintf("%s\n\n%s\n%s", header, layout, statusBar)
	return appStyle.Width(m.Width).Height(m.Height).Render(body)
}