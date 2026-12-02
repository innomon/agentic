package workspace

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExecRunner_BasicExecution(t *testing.T) {
	wsDir := t.TempDir()
	runner := NewExecRunner()

	res, err := runner.Run(context.Background(), RunRequest{
		Command:      "echo 'hello from sandbox'",
		WorkspaceDir: wsDir,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if res.ExitCode != 0 {
		t.Errorf("Expected exit code 0, got %d", res.ExitCode)
	}
	if !strings.Contains(res.Stdout, "hello from sandbox") {
		t.Errorf("Unexpected stdout: %q", res.Stdout)
	}
	if res.Truncated {
		t.Errorf("Expected truncated=false")
	}
}

func TestExecRunner_WorkingDirAndFileCreation(t *testing.T) {
	wsDir := t.TempDir()
	runner := NewExecRunner()

	res, err := runner.Run(context.Background(), RunRequest{
		Command:      "pwd && echo 42 > answer.txt",
		WorkspaceDir: wsDir,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("Expected exit code 0, got %d (stderr: %s)", res.ExitCode, res.Stderr)
	}

	// Verify file was written inside wsDir
	content, err := os.ReadFile(wsDir + "/answer.txt")
	if err != nil {
		t.Fatalf("Failed to read answer.txt: %v", err)
	}
	if strings.TrimSpace(string(content)) != "42" {
		t.Errorf("Expected '42', got %q", string(content))
	}
}

func TestExecRunner_EnvironmentIsolation(t *testing.T) {
	wsDir := t.TempDir()
	runner := NewExecRunner()

	// Set a sensitive host env var
	t.Setenv("SENSITIVE_SECRET_TOKEN", "supersecret123")

	res, err := runner.Run(context.Background(), RunRequest{
		Command:      "echo SECRET=$SENSITIVE_SECRET_TOKEN HOME=$HOME TMPDIR=$TMPDIR",
		WorkspaceDir: wsDir,
		Env:          map[string]string{"CUSTOM_VAR": "custom_val"},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if strings.Contains(res.Stdout, "supersecret123") {
		t.Errorf("Host secret leaked into child process: %s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "HOME="+wsDir) {
		t.Errorf("Expected HOME to point to workspace dir, got %s", res.Stdout)
	}
}

func TestExecRunner_TimeoutAndExitCode(t *testing.T) {
	wsDir := t.TempDir()
	runner := NewExecRunner()

	// Failure exit code
	res, err := runner.Run(context.Background(), RunRequest{
		Command:      "exit 42",
		WorkspaceDir: wsDir,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.ExitCode != 42 {
		t.Errorf("Expected exit code 42, got %d", res.ExitCode)
	}

	// Timeout enforcement
	res, err = runner.Run(context.Background(), RunRequest{
		Command:      "sleep 5",
		WorkspaceDir: wsDir,
		Timeout:      100 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("Expected exit code -1 for timeout, got %d", res.ExitCode)
	}
	if !strings.Contains(res.Stderr, "timed out") {
		t.Errorf("Expected timeout message in stderr, got %q", res.Stderr)
	}
}

func TestExecRunner_OutputTruncation(t *testing.T) {
	wsDir := t.TempDir()
	runner := NewExecRunner()

	res, err := runner.Run(context.Background(), RunRequest{
		Command:        "echo '12345678901234567890'",
		WorkspaceDir:   wsDir,
		MaxOutputBytes: 10,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !res.Truncated {
		t.Errorf("Expected truncated=true")
	}
	if len(res.Stdout) > 10 {
		t.Errorf("Expected stdout length <= 10, got %d", len(res.Stdout))
	}
}
