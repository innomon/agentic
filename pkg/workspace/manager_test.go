package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeSessionID(t *testing.T) {
	m := NewManager(t.TempDir())

	tests := []struct {
		input    string
		expected string
	}{
		{"", "default-session"},
		{"   ", "default-session"},
		{"session-1", "session-1"},
		{"session_123", "session_123"},
		{"../../etc/passwd", "______etc_passwd"},
		{"alpha/beta:gamma", "alpha_beta_gamma"},
		{"???!!!", "default-session"},
		{"normal-session-abc_123", "normal-session-abc_123"},
	}

	for _, tt := range tests {
		got := m.SanitizeSessionID(tt.input)
		if got != tt.expected {
			t.Errorf("SanitizeSessionID(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestResolvePathJail(t *testing.T) {
	tempDir := t.TempDir()
	m := NewManager(tempDir)
	sessionID := "jail-test"

	wsDir, err := m.SessionDir(sessionID)
	if err != nil {
		t.Fatalf("SessionDir failed: %v", err)
	}

	// Normal paths
	p, err := m.ResolvePath(sessionID, "file.txt")
	if err != nil {
		t.Fatalf("ResolvePath normal failed: %v", err)
	}
	expected := filepath.Join(wsDir, "file.txt")
	if p != expected {
		t.Errorf("ResolvePath = %q, want %q", p, expected)
	}

	// Root path
	p, err = m.ResolvePath(sessionID, ".")
	if err != nil {
		t.Fatalf("ResolvePath . failed: %v", err)
	}
	if p != wsDir {
		t.Errorf("ResolvePath . = %q, want %q", p, wsDir)
	}

	// Leading slash should be treated as relative to workspace
	p, err = m.ResolvePath(sessionID, "/calc.py")
	if err != nil {
		t.Fatalf("ResolvePath /calc.py failed: %v", err)
	}
	expected = filepath.Join(wsDir, "calc.py")
	if p != expected {
		t.Errorf("ResolvePath /calc.py = %q, want %q", p, expected)
	}

	// Directory traversal attempts
	escapeTests := []string{
		"../outside.txt",
		"../../outside.txt",
		"sub/../../outside.txt",
		"sub/../../../etc/passwd",
	}

	for _, esc := range escapeTests {
		_, err := m.ResolvePath(sessionID, esc)
		if err == nil || err != ErrPathEscape {
			t.Errorf("ResolvePath(%q) expected ErrPathEscape, got %v", esc, err)
		}
	}
}

func TestSymlinkEscapePrevention(t *testing.T) {
	tempDir := t.TempDir()
	m := NewManager(tempDir)
	sessionID := "symlink-test"

	wsDir, err := m.SessionDir(sessionID)
	if err != nil {
		t.Fatalf("SessionDir failed: %v", err)
	}

	// Create a directory outside the workspace
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatalf("WriteFile outside failed: %v", err)
	}

	// Create a symlink inside the workspace pointing to outsideDir
	symlinkPath := filepath.Join(wsDir, "escape_link")
	if err := os.Symlink(outsideDir, symlinkPath); err != nil {
		t.Skipf("Symlink creation not supported: %v", err)
	}

	// Attempt to resolve through symlink
	_, err = m.ResolvePath(sessionID, "escape_link/secret.txt")
	if err != ErrPathEscape {
		t.Errorf("Expected ErrPathEscape for symlink escape, got %v", err)
	}
}

func TestWriteAndReadFile(t *testing.T) {
	tempDir := t.TempDir()
	m := NewManager(tempDir)
	sessionID := "rw-test"

	// Atomic write
	writtenPath, bytesWritten, err := m.WriteFile(sessionID, "nested/hello.txt", "Hello Workspace", false)
	if err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if writtenPath != "nested/hello.txt" || bytesWritten != len("Hello Workspace") {
		t.Errorf("WriteFile return mismatch: path=%q, bytes=%d", writtenPath, bytesWritten)
	}

	// Read back
	rPath, content, truncated, err := m.ReadFile(sessionID, "nested/hello.txt", 1024)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if rPath != "nested/hello.txt" || content != "Hello Workspace" || truncated {
		t.Errorf("ReadFile mismatch: path=%q, content=%q, truncated=%v", rPath, content, truncated)
	}

	// Append write
	_, _, err = m.WriteFile(sessionID, "nested/hello.txt", " - Appended", true)
	if err != nil {
		t.Fatalf("WriteFile append failed: %v", err)
	}

	_, content, truncated, err = m.ReadFile(sessionID, "nested/hello.txt", 1024)
	if err != nil {
		t.Fatalf("ReadFile after append failed: %v", err)
	}
	if content != "Hello Workspace - Appended" || truncated {
		t.Errorf("ReadFile after append mismatch: content=%q", content)
	}

	// Bounded read truncation
	_, content, truncated, err = m.ReadFile(sessionID, "nested/hello.txt", 5)
	if err != nil {
		t.Fatalf("ReadFile bounded failed: %v", err)
	}
	if !truncated || content != "Hello" {
		t.Errorf("ReadFile bounded mismatch: content=%q, truncated=%v", content, truncated)
	}
}

func TestListFilesAndResetWorkspace(t *testing.T) {
	tempDir := t.TempDir()
	m := NewManager(tempDir)
	sessionID := "list-reset-test"

	_, _, _ = m.WriteFile(sessionID, "file1.txt", "one", false)
	_, _, _ = m.WriteFile(sessionID, "sub/file2.txt", "two", false)

	// Flat list
	entries, err := m.ListFiles(sessionID, ".", false)
	if err != nil {
		t.Fatalf("ListFiles flat failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("ListFiles flat expected 2 entries, got %d", len(entries))
	}

	// Recursive list
	recEntries, err := m.ListFiles(sessionID, ".", true)
	if err != nil {
		t.Fatalf("ListFiles recursive failed: %v", err)
	}
	if len(recEntries) < 3 { // file1.txt, sub (dir), sub/file2.txt
		t.Fatalf("ListFiles recursive expected at least 3 entries, got %d", len(recEntries))
	}

	foundSubFile := false
	for _, e := range recEntries {
		if strings.HasSuffix(e.Path, "file2.txt") {
			foundSubFile = true
		}
	}
	if !foundSubFile {
		t.Errorf("Recursive entries missing sub/file2.txt: %+v", recEntries)
	}

	// Reset without confirmation fails
	_, err = m.ResetWorkspace(sessionID, false)
	if err != ErrResetNotConfirmed {
		t.Errorf("Reset without confirmation expected ErrResetNotConfirmed, got %v", err)
	}

	// Reset with confirmation succeeds
	clearedID, err := m.ResetWorkspace(sessionID, true)
	if err != nil {
		t.Fatalf("ResetWorkspace failed: %v", err)
	}
	if clearedID != sessionID {
		t.Errorf("ResetWorkspace returned ID=%q, want %q", clearedID, sessionID)
	}

	// Post-reset list should be empty
	entriesAfter, err := m.ListFiles(sessionID, ".", false)
	if err != nil {
		t.Fatalf("ListFiles after reset failed: %v", err)
	}
	if len(entriesAfter) != 0 {
		t.Errorf("Expected 0 entries after reset, got %d", len(entriesAfter))
	}
}
