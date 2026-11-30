package ui

import (
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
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

// Model stores the application state for the Bubble Tea UI.
type Model struct {
	ActiveView ViewMode
	Width      int
	Height     int

	// Log viewport
	Viewport viewport.Model
	Ready    bool
	LogBuf   string

	// Task state
	Running     bool
	Status      string
	LastCmd     []string
	LastDuration time.Duration
	Runner      *runner.TaskRunner
	MsgCh       chan tea.Msg

	// Auto-scroll preference
	AutoScroll bool
}

// NewModel builds the initial application state for the TUI.
func NewModel() Model {
	return Model{
		ActiveView:  DashboardView,
		Status:      "IDLE",
		AutoScroll:  true,
	}
}