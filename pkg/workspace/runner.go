package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultCommandTimeout = 15 * time.Second
	MaxCommandTimeout     = 60 * time.Second
	DefaultMaxOutputBytes = 1 * 1024 * 1024 // 1 MiB
)

// RunRequest encapsulates command execution parameters.
type RunRequest struct {
	Command        string
	WorkspaceDir   string
	Timeout        time.Duration
	MaxOutputBytes int
	Env            map[string]string
}

// RunResult contains the structured output of a command execution.
type RunResult struct {
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	ExitCode   int    `json:"exit_code"`
	DurationMS int64  `json:"duration_ms"`
	Truncated  bool   `json:"truncated"`
}

// Runner is the interface for executing commands in a sandboxed session workspace.
type Runner interface {
	Run(ctx context.Context, req RunRequest) (*RunResult, error)
}

// ExecRunner runs shell commands using os/exec with strict timeout, directory, and env sandboxing.
type ExecRunner struct{}

// NewExecRunner returns a new ExecRunner.
func NewExecRunner() *ExecRunner {
	return &ExecRunner{}
}

type boundedBuffer struct {
	limit     int
	buf       strings.Builder
	written   int
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.written += len(p)
	if b.buf.Len() < b.limit {
		toWrite := len(p)
		if b.buf.Len()+toWrite > b.limit {
			toWrite = b.limit - b.buf.Len()
			b.truncated = true
		}
		_, _ = b.buf.Write(p[:toWrite])
	} else {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string {
	return b.buf.String()
}

// Run executes a command inside the session's workspace directory.
func (r *ExecRunner) Run(ctx context.Context, req RunRequest) (*RunResult, error) {
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultCommandTimeout
	} else if timeout > MaxCommandTimeout {
		timeout = MaxCommandTimeout
	}

	maxOutput := req.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = DefaultMaxOutputBytes
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "sh", "-c", req.Command)
	cmd.Dir = req.WorkspaceDir
	cmd.WaitDelay = 200 * time.Millisecond
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			// Kill the entire process group
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}

	tmpDir := filepath.Join(req.WorkspaceDir, ".tmp")
	_ = os.MkdirAll(tmpDir, 0o755)

	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		pathEnv = "/usr/local/bin:/usr/bin:/bin"
	}

	envList := []string{
		"PATH=" + pathEnv,
		"HOME=" + req.WorkspaceDir,
		"TMPDIR=" + tmpDir,
	}
	for k, v := range req.Env {
		envList = append(envList, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = envList

	stdoutBuf := &boundedBuffer{limit: maxOutput}
	stderrBuf := &boundedBuffer{limit: maxOutput}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	start := time.Now()
	err := cmd.Run()
	durationMS := time.Since(start).Milliseconds()

	exitCode := 0
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			exitCode = -1
			_, _ = stderrBuf.Write([]byte(fmt.Sprintf("\nCommand timed out after %v", timeout)))
		} else {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = -1
				_, _ = stderrBuf.Write([]byte(fmt.Sprintf("\nCommand execution failed: %v", err)))
			}
		}
	}

	return &RunResult{
		Stdout:     stdoutBuf.String(),
		Stderr:     stderrBuf.String(),
		ExitCode:   exitCode,
		DurationMS: durationMS,
		Truncated:  stdoutBuf.truncated || stderrBuf.truncated,
	}, nil
}
