package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/Ngbcoder/gobuild/internal/config"
	"github.com/Ngbcoder/gobuild/internal/runner"
)

// ViewMode tracks which screen is active within the TUI.
type ViewMode string

const (
	DashboardView ViewMode = "dashboard"
	LogsView      ViewMode = "logs"
	PluginView    ViewMode = "plugins"
	ConfigView    ViewMode = "config"
)

// LogChunkMsg carries a single streamed output line.
type LogChunkMsg struct {
	Text  string
	IsErr bool
}

// TaskStartedMsg signals that a task has begun.
type TaskStartedMsg struct{}

// TaskFinishedMsg carries the outcome of a finished task.
type TaskFinishedMsg struct {
	Err      error
	Duration time.Duration
	ExitCode int
}

// ProjectsLoadedMsg carries discovered projects.
type ProjectsLoadedMsg struct {
	Projects []config.DiscoveredProject
	Err      error
}

// GradleModulesLoadedMsg carries discovered Gradle modules.
type GradleModulesLoadedMsg struct {
	Modules []string
	Err     error
}

// Model stores the application state for the Bubble Tea UI.
type Model struct {
	ActiveView ViewMode
	Width      int
	Height     int

	// Projects
	Projects     []config.DiscoveredProject
	ProjectsErr  error
	ProjectsLoaded bool
	Selected     int

	// Log viewport
	Viewport viewport.Model
	Ready    bool
	LogBuf   string

	// Task state
	Running      bool
	Status       string
	LastCmd      []string
	LastProject  string
	LastDuration time.Duration
	Runner       *runner.TaskRunner
	MsgCh        chan tea.Msg

	// Per-project status
	Statuses   map[string]string
	Durations  map[string]time.Duration

	// Gradle module picker
	GradleModules      []string
	GradleModulesErr   error
	GradleModulesLoaded bool
	LoadingModules     bool
	ModulePicker       bool
	ModuleIndex        int
	ActiveModule       string

	// Confirm prompt (e.g. ADB install)
	ConfirmPrompt  bool
	ConfirmMessage string
	ConfirmCmd     []string

	// ADB connect prompt
	AdbConnectPrompt bool
	AdbInput         textinput.Model

	// Auto-scroll preference
	AutoScroll bool
}

// NewModel builds the initial application state for the TUI.
func NewModel() Model {
	ti := textinput.New()
	ti.Placeholder = "192.168.1.10:5555"
	ti.Focus()
	ti.CharLimit = 64
	ti.Width = 30
	return Model{
		ActiveView:  DashboardView,
		Status:      "IDLE",
		AutoScroll:  true,
		Statuses:    map[string]string{},
		Durations:   map[string]time.Duration{},
		AdbInput:    ti,
	}
}