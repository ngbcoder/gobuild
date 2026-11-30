package runner

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// TaskRunner owns the exec lifecycle for a single task.
type TaskRunner struct {
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
}

// NewTaskRunner creates a cancellable runner for a shell-backed task.
func NewTaskRunner(parent context.Context) *TaskRunner {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return &TaskRunner{ctx: ctx, cancel: cancel}
}

// Context returns the runner-scoped context.
func (r *TaskRunner) Context() context.Context {
	return r.ctx
}

// Cancel stops any active task execution.
func (r *TaskRunner) Cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

// Run executes a command using the runner-scoped context and returns the combined output.
func (r *TaskRunner) Run(name string, args ...string) (string, error) {
	cmd := exec.CommandContext(r.ctx, name, args...)
	return captureOutput(cmd)
}

func captureOutput(cmd *exec.Cmd) (string, error) {
	if cmd == nil {
		return "", nil
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		combined := stdout.String() + stderr.String()
		if strings.TrimSpace(combined) == "" {
			return "", err
		}
		return combined, err
	}

	combined := stdout.String() + stderr.String()
	return strings.TrimSpace(combined), nil
}

// RunWithTimeout executes a command and terminates it if it exceeds the timeout.
func RunWithTimeout(parent context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	return captureOutput(cmd)
}

// AdbHasDevice reports whether at least one ADB device is connected.
func AdbHasDevice() (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "adb", "devices")
	out, err := captureOutput(cmd)
	if err != nil {
		return false, out
	}
	lines := strings.Split(out, "\n")
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == "device" {
			return true, out
		}
	}
	return false, out
}

// LogLine is a single chunk of output produced by a streaming task.
type LogLine struct {
	Text  string
	IsErr bool
}

// StreamResult summarizes the outcome of a streaming task.
type StreamResult struct {
	Err      error
	Duration time.Duration
	ExitCode int
}

// Start launches name with args using the runner-scoped context and returns
// channels for output lines and the final result. The line channel is closed
// once all output has been delivered; the result channel receives exactly one
// value. Callers must drain the line channel (or range over it) to avoid
// blocking the producer goroutines.
func (r *TaskRunner) Start(name string, args ...string) (<-chan LogLine, <-chan StreamResult, error) {
	cmd := exec.CommandContext(r.ctx, name, args...)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	lineCh := make(chan LogLine, 64)
	resultCh := make(chan StreamResult, 1)

	start := time.Now()

	var wg sync.WaitGroup
	wg.Add(2)

	scan := func(reader io.Reader, isErr bool) {
		defer wg.Done()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			lineCh <- LogLine{Text: scanner.Text(), IsErr: isErr}
		}
	}

	go scan(stdoutPipe, false)
	go scan(stderrPipe, true)

	go func() {
		wg.Wait()
		err := cmd.Wait()
		exitCode := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				exitCode = ee.ExitCode()
			} else {
				exitCode = -1
			}
		}
		resultCh <- StreamResult{Err: err, Duration: time.Since(start), ExitCode: exitCode}
		close(lineCh)
	}()

	return lineCh, resultCh, nil
}
