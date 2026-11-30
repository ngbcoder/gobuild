package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/Ngbcoder/gobuild/internal/config"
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
	selStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229"))
)

// Init is the Bubble Tea startup hook.
func (m Model) Init() tea.Cmd {
	return func() tea.Msg {
		projs, err := config.ScanProjects(".")
		return ProjectsLoadedMsg{Projects: projs, Err: err}
	}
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

	case ProjectsLoadedMsg:
		if msg.Err != nil {
			m.ProjectsErr = msg.Err
		} else {
			m.Projects = msg.Projects
			m.ProjectsLoaded = true
			if m.Selected >= len(m.Projects) {
				m.Selected = 0
			}
		}
		return m, nil

	case GradleModulesLoadedMsg:
		m.LoadingModules = false
		if msg.Err != nil {
			m.GradleModulesErr = msg.Err
		} else {
			m.GradleModules = msg.Modules
			m.GradleModulesLoaded = true
			m.ModulePicker = true
			m.ModuleIndex = 0
		}
		return m, nil

	case tea.KeyMsg:
		// ADB connect prompt
		if m.AdbConnectPrompt {
			switch msg.String() {
			case "enter":
				addr := strings.TrimSpace(m.AdbInput.Value())
				m.AdbConnectPrompt = false
				m.AdbInput.SetValue("")
				if addr == "" {
					return m, nil
				}
				return m.startTask("adb", "connect", addr)
			case "esc":
				m.AdbConnectPrompt = false
				m.AdbInput.SetValue("")
				return m, nil
			}
			var cmd tea.Cmd
			m.AdbInput, cmd = m.AdbInput.Update(msg)
			return m, cmd
		}

		// Confirm prompt (e.g. ADB install)
		if m.ConfirmPrompt {
			switch msg.String() {
			case "y", "Y":
				m.ConfirmPrompt = false
				if len(m.ConfirmCmd) > 0 {
					// If this is an ADB install, verify a device is connected first.
					if len(m.ConfirmCmd) > 0 && m.ConfirmCmd[0] == "adb" {
						ok, out := runner.AdbHasDevice()
						if !ok {
							m.LogBuf += "\n--- adb: no devices connected ---\n"
							if strings.TrimSpace(out) != "" {
								m.LogBuf += out + "\n"
							}
							m.Viewport.SetContent(m.LogBuf)
							m.Viewport.GotoBottom()
							m.ConfirmCmd = nil
							return m, nil
						}
					}
					cmd := m.ConfirmCmd
					m.ConfirmCmd = nil
					return m.startTask(cmd...)
				}
				return m, nil
			case "n", "N", "esc":
				m.ConfirmPrompt = false
				m.ConfirmCmd = nil
				return m, nil
			}
			return m, nil
		}

		// Gradle module picker mode
		if m.ModulePicker {
			total := len(m.GradleModules) + 1
			switch msg.String() {
			case "esc":
				m.ModulePicker = false
				return m, nil
			case "up", "k":
				m.ModuleIndex--
				if m.ModuleIndex < 0 {
					m.ModuleIndex = total - 1
				}
				return m, nil
			case "down", "j":
				m.ModuleIndex++
				if m.ModuleIndex >= total {
					m.ModuleIndex = 0
				}
				return m, nil
			case "enter":
				if m.ModuleIndex == 0 {
					m.ActiveModule = ""
				} else {
					idx := m.ModuleIndex - 1
					if idx >= 0 && idx < len(m.GradleModules) {
						m.ActiveModule = m.GradleModules[idx]
					}
				}
				m.ModulePicker = false
				return m, nil
			}
			return m, nil
		}

		// Global quit
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			if m.Runner != nil {
				m.Runner.Cancel()
			}
			return m, tea.Quit
		}

		// Manual viewport scrolling
		switch msg.String() {
		case "up", "down", "pgup", "pgdown", "home", "end":
			// If projects list has focus-ish: up/down move selection when not in logs view
			if m.ActiveView != LogsView && (msg.String() == "up" || msg.String() == "down") {
				if len(m.Projects) > 0 {
					if msg.String() == "up" {
						m.Selected--
						if m.Selected < 0 {
							m.Selected = len(m.Projects) - 1
						}
						m.ActiveModule = ""
					} else {
						m.Selected++
						if m.Selected >= len(m.Projects) {
							m.Selected = 0
						}
						m.ActiveModule = ""
					}
				}
				return m, nil
			}
			var cmd tea.Cmd
			m.Viewport, cmd = m.Viewport.Update(msg)
			return m, cmd
		}

		switch msg.String() {
		case "b":
			if m.Running {
				return m, nil
			}
			p, ok := m.selectedProject()
			if !ok {
				return m, nil
			}
			var cmd []string
			if p.Language == "kotlin" && m.ActiveModule != "" {
				cmd = []string{"./gradlew", m.ActiveModule + ":build"}
			} else {
				cmd = splitCmd(p.BuildCmd)
				if len(cmd) == 0 {
					bc, _ := config.DefaultCommands(p.Language)
					cmd = splitCmd(bc)
				}
			}
			if len(cmd) == 0 {
				return m, nil
			}
			m.LastCmd = cmd
			m.LastProject = p.Name
			return m.startTask(cmd...)
		case "t":
			if m.Running {
				return m, nil
			}
			p, ok := m.selectedProject()
			if !ok {
				return m, nil
			}
			var cmd []string
			if p.Language == "kotlin" && m.ActiveModule != "" {
				cmd = []string{"./gradlew", m.ActiveModule + ":test"}
			} else {
				cmd = splitCmd(p.TestCmd)
				if len(cmd) == 0 {
					_, tc := config.DefaultCommands(p.Language)
					cmd = splitCmd(tc)
				}
			}
			if len(cmd) == 0 {
				return m, nil
			}
			m.LastCmd = cmd
			m.LastProject = p.Name
			return m.startTask(cmd...)
		case "k":
			if m.Runner != nil && m.Running {
				m.Runner.Cancel()
			}
			return m, nil
		case "a":
			m.AdbConnectPrompt = true
			m.AdbInput.SetValue("")
			m.AdbInput.Focus()
			return m, textinput.Blink
		case "g":
			p, ok := m.selectedProject()
			if !ok || p.Language != "kotlin" {
				return m, nil
			}
			m.LoadingModules = true
			m.GradleModules = nil
			m.GradleModulesLoaded = false
			m.GradleModulesErr = nil
			path := p.Path
			return m, func() tea.Msg {
				mods, err := config.GradleModules(path)
				return GradleModulesLoadedMsg{Modules: mods, Err: err}
			}
		case "r":
			if m.Running {
				if m.Runner != nil {
					m.Runner.Cancel()
				}
			}
			if len(m.LastCmd) == 0 {
				p, ok := m.selectedProject()
				if ok {
					cmd := splitCmd(p.TestCmd)
					if len(cmd) == 0 {
						_, tc := config.DefaultCommands(p.Language)
						cmd = splitCmd(tc)
					}
					m.LastCmd = cmd
					m.LastProject = p.Name
				}
			}
			if len(m.LastCmd) == 0 {
				return m, nil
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
			if m.LastProject != "" {
				m.Statuses[m.LastProject] = "FAILED"
			}
		} else {
			m.Status = "PASSED"
			if m.LastProject != "" {
				m.Statuses[m.LastProject] = "PASSED"
			}
			// Android: offer ADB install after a successful build.
			isBuild := len(m.LastCmd) > 0 && (m.LastCmd[len(m.LastCmd)-1] == "build" || strings.HasSuffix(m.LastCmd[len(m.LastCmd)-1], ":build"))
			if isBuild {
				for _, p := range m.Projects {
					if p.Name != m.LastProject {
						continue
					}
					android := p.IsAndroid
					modulePath := ""
					if m.ActiveModule != "" {
						modulePath = strings.TrimPrefix(m.ActiveModule, ":")
						modulePath = strings.ReplaceAll(modulePath, ":", "/")
						if config.IsAndroidProject(filepath.Join(p.Path, modulePath)) {
							android = true
						}
					} else {
						// Root build: treat as Android if any module is Android.
						mods, _ := config.GradleModules(p.Path)
						for _, mod := range mods {
							mp := strings.TrimPrefix(mod, ":")
							mp = strings.ReplaceAll(mp, ":", "/")
							if config.IsAndroidProject(filepath.Join(p.Path, mp)) {
								android = true
								break
							}
						}
					}
					if !android {
						continue
					}
					apk := config.FindLatestApk(p.Path)
					if modulePath != "" {
						apk = config.FindLatestApk(filepath.Join(p.Path, modulePath))
						if apk == "" {
							apk = config.FindLatestApk(p.Path)
						}
					}
					var cmd []string
					if apk != "" {
						cmd = []string{"adb", "install", "-r", apk}
					} else if m.ActiveModule != "" {
						cmd = []string{"./gradlew", m.ActiveModule + ":installDebug"}
					} else {
						cmd = []string{"./gradlew", "installDebug"}
					}
					m.ConfirmPrompt = true
					m.ConfirmMessage = "Build succeeded. Install APK to device via ADB? (y/n)"
					m.ConfirmCmd = cmd
					break
				}
			}
		}
		m.Durations[m.LastProject] = msg.Duration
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

func (m *Model) selectedProject() (config.DiscoveredProject, bool) {
	if len(m.Projects) == 0 || m.Selected < 0 || m.Selected >= len(m.Projects) {
		return config.DiscoveredProject{}, false
	}
	return m.Projects[m.Selected], true
}

func splitCmd(s string) []string {
	return strings.Fields(s)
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
	if m.LastProject != "" {
		m.Statuses[m.LastProject] = "RUNNING..."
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

	// ADB connect overlay
	if m.AdbConnectPrompt {
		lines := []string{
			headerStyle.Render("ADB Connect"),
			"Enter device address (ip:port):",
			m.AdbInput.View(),
			"",
			statusStyle.Render("[Enter] Connect  [Esc] Cancel"),
		}
		box := paneStyle.Width(50).Render(strings.Join(lines, "\n"))
		return appStyle.Width(m.Width).Height(m.Height).Render(
			lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box),
		)
	}

	// Confirm prompt overlay
	if m.ConfirmPrompt {
		lines := []string{
			headerStyle.Render("Confirm"),
			m.ConfirmMessage,
			"",
			statusStyle.Render("[y] Yes  [n] No"),
		}
		box := paneStyle.Width(50).Render(strings.Join(lines, "\n"))
		return appStyle.Width(m.Width).Height(m.Height).Render(
			lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box),
		)
	}

	// Gradle module picker overlay
	if m.ModulePicker || m.LoadingModules {
		var lines []string
		lines = append(lines, headerStyle.Render("Gradle Modules"))
		if m.LoadingModules {
			lines = append(lines, "loading...")
		} else if m.GradleModulesErr != nil {
			lines = append(lines, "error: "+m.GradleModulesErr.Error())
		} else {
			// entry 0 = root (all modules)
			rootLabel := "root (all modules)"
			if m.ModuleIndex == 0 {
				lines = append(lines, selStyle.Render("> "+rootLabel))
			} else {
				lines = append(lines, "  "+rootLabel)
			}
			for i, mod := range m.GradleModules {
				label := mod
				if len(label) > 0 && label[0] == ':' {
					label = label[1:]
				}
				if i+1 == m.ModuleIndex {
					lines = append(lines, selStyle.Render("> "+label))
				} else {
					lines = append(lines, "  "+label)
				}
			}
		}
		lines = append(lines, "")
		lines = append(lines, statusStyle.Render("[↑/↓] Move  [Enter] Select  [Esc] Cancel"))
		box := paneStyle.Width(40).Render(strings.Join(lines, "\n"))
		return appStyle.Width(m.Width).Height(m.Height).Render(
			lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box),
		)
	}

	// Sidebar content
	var sidebarLines []string
	sidebarLines = append(sidebarLines, "Projects")
	if m.ProjectsErr != nil {
		sidebarLines = append(sidebarLines, "error: "+m.ProjectsErr.Error())
	} else if !m.ProjectsLoaded {
		sidebarLines = append(sidebarLines, "scanning...")
	} else if len(m.Projects) == 0 {
		sidebarLines = append(sidebarLines, "no projects found")
	} else {
		for i, p := range m.Projects {
			status := m.Statuses[p.Name]
			if status == "" {
				status = "IDLE"
			}
			color := statusStyle
			switch status {
			case "PASSED":
				color = passStyle
			case "FAILED":
				color = failStyle
			case "RUNNING...":
				color = runStyle
			}
			line := fmt.Sprintf("%s  [%s]", p.Name, color.Render(status))
			if i == m.Selected {
				line = selStyle.Render("> " + line)
			} else {
				line = "  " + line
			}
			sidebarLines = append(sidebarLines, line)
		}
	}
	sidebarLines = append(sidebarLines, "")
	if m.ActiveModule != "" {
		sidebarLines = append(sidebarLines, "Module: "+m.ActiveModule)
	}
	sidebarLines = append(sidebarLines, "Status: "+m.statusColor(m.Status).Render(m.Status))
	sidebar := paneStyle.Width(sidebarWidth).Render(strings.Join(sidebarLines, "\n"))

	var logsContent string
	if m.Ready {
		logsContent = m.Viewport.View()
	} else {
		logsContent = "Logs\nBuild output appears here.\nReady for the next task."
	}
	logs := paneStyle.Width(logsWidth).Render(logsContent)
	header := headerStyle.Render("Gobuild")
	layout := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, logs)
	statusBar := statusStyle.Render("[↑/↓] Select  [b] Build  [t] Test  [g] Modules  [a] ADB Connect  [r] Rerun  [k] Kill  [Tab] Focus  [q] Quit")
	if m.LastDuration > 0 {
		statusBar += statusStyle.Render(fmt.Sprintf("   last: %s", m.LastDuration.Round(time.Millisecond)))
	}
	body := fmt.Sprintf("%s\n\n%s\n%s", header, layout, statusBar)
	return appStyle.Width(m.Width).Height(m.Height).Render(body)
}

func (m Model) statusColor(s string) lipgloss.Style {
	switch s {
	case "PASSED":
		return passStyle
	case "FAILED":
		return failStyle
	case "RUNNING...":
		return runStyle
	default:
		return statusStyle
	}
}