package workspace

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var (
	ErrPathEscape        = errors.New("path escapes workspace jail")
	ErrResetNotConfirmed = errors.New("workspace reset requires confirm=true")

	sessionSanitizeRegex = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

const (
	DefaultMaxReadBytes = 256 * 1024       // 256 KiB
	AbsoluteMaxReadBytes = 1 * 1024 * 1024 // 1 MiB
	DefaultWorkspaceRoot = "./data/workspaces"
)

// FileEntry represents a file or directory inside the workspace.
type FileEntry struct {
	Path string `json:"path"`
	Type string `json:"type"` // "file" or "dir"
	Size int64  `json:"size"`
}

// Manager manages session-scoped persistent filesystem workspaces.
type Manager struct {
	root  string
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// NewManager creates a new workspace manager rooted at the specified directory.
func NewManager(root string) *Manager {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		if env := os.Getenv("WORKSPACE_ROOT"); env != "" {
			trimmed = env
		} else {
			trimmed = DefaultWorkspaceRoot
		}
	}
	return &Manager{
		root:  filepath.Clean(trimmed),
		locks: make(map[string]*sync.Mutex),
	}
}

// Root returns the root directory containing all session workspaces.
func (m *Manager) Root() string {
	return m.root
}

// SanitizeSessionID sanitizes a session ID into a safe filesystem segment.
func (m *Manager) SanitizeSessionID(sessionID string) string {
	trimmed := strings.TrimSpace(sessionID)
	if trimmed == "" {
		return "default-session"
	}
	sanitized := sessionSanitizeRegex.ReplaceAllString(trimmed, "_")
	// If all characters were sanitized to underscores or empty
	if strings.Trim(sanitized, "_") == "" {
		return "default-session"
	}
	return sanitized
}

// LockSession acquires a mutex for the given session ID and returns an unlock function.
func (m *Manager) LockSession(sessionID string) func() {
	sID := m.SanitizeSessionID(sessionID)
	m.mu.Lock()
	l, ok := m.locks[sID]
	if !ok {
		l = &sync.Mutex{}
		m.locks[sID] = l
	}
	m.mu.Unlock()

	l.Lock()
	return l.Unlock
}

// SessionDir returns the absolute or clean path to the session's workspace root.
func (m *Manager) SessionDir(sessionID string) (string, error) {
	sID := m.SanitizeSessionID(sessionID)
	dir := filepath.Join(m.root, sID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create session workspace dir: %w", err)
	}
	return dir, nil
}

// ResolvePath resolves a workspace-relative path inside the session's jailed directory.
func (m *Manager) ResolvePath(sessionID, relPath string) (string, error) {
	wsDir, err := m.SessionDir(sessionID)
	if err != nil {
		return "", err
	}

	cleanRel := filepath.Clean(strings.TrimSpace(relPath))
	if cleanRel == "" || cleanRel == "." || cleanRel == string(filepath.Separator) {
		return wsDir, nil
	}

	// Strip leading slashes to treat all paths as workspace-relative
	cleanRel = strings.TrimLeft(cleanRel, "/\\")
	target := filepath.Join(wsDir, cleanRel)

	rel, err := filepath.Rel(wsDir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrPathEscape
	}

	// Symlink escape check on existing path components
	evalWS, err := filepath.EvalSymlinks(wsDir)
	if err != nil {
		evalWS = wsDir
	}

	// Find longest existing ancestor of target
	cur := target
	for {
		if _, err := os.Lstat(cur); err == nil {
			evalCur, err := filepath.EvalSymlinks(cur)
			if err == nil {
				evalRel, err := filepath.Rel(evalWS, evalCur)
				if err != nil || evalRel == ".." || strings.HasPrefix(evalRel, ".."+string(filepath.Separator)) {
					return "", ErrPathEscape
				}
			}
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur || parent == "." {
			break
		}
		cur = parent
	}

	return target, nil
}

// WriteFile writes content to a file inside the session's workspace.
// If appendMode is false, the write is performed atomically via a temp file and rename.
func (m *Manager) WriteFile(sessionID, path, content string, appendMode bool) (string, int, error) {
	unlock := m.LockSession(sessionID)
	defer unlock()

	target, err := m.ResolvePath(sessionID, path)
	if err != nil {
		return "", 0, err
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, fmt.Errorf("failed to create directory %q: %w", dir, err)
	}

	bytesData := []byte(content)
	if appendMode {
		f, err := os.OpenFile(target, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return "", 0, fmt.Errorf("failed to open file for append: %w", err)
		}
		defer f.Close()

		n, err := f.Write(bytesData)
		if err != nil {
			return "", 0, fmt.Errorf("failed to append file: %w", err)
		}
		if err := f.Sync(); err != nil {
			return "", 0, fmt.Errorf("failed to sync appended file: %w", err)
		}
		return path, n, nil
	}

	// Atomic write via temp file
	tmpFile, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return "", 0, fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpName)
	}()

	n, err := tmpFile.Write(bytesData)
	if err != nil {
		return "", 0, fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return "", 0, fmt.Errorf("failed to sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", 0, fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Rename(tmpName, target); err != nil {
		return "", 0, fmt.Errorf("failed to atomic rename file: %w", err)
	}

	return path, n, nil
}

// ReadFile reads bounded content from a file inside the session's workspace.
func (m *Manager) ReadFile(sessionID, path string, maxBytes int) (string, string, bool, error) {
	unlock := m.LockSession(sessionID)
	defer unlock()

	target, err := m.ResolvePath(sessionID, path)
	if err != nil {
		return "", "", false, err
	}

	limit := maxBytes
	if limit <= 0 {
		limit = DefaultMaxReadBytes
	} else if limit > AbsoluteMaxReadBytes {
		limit = AbsoluteMaxReadBytes
	}

	f, err := os.Open(target)
	if err != nil {
		return "", "", false, fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	buf := make([]byte, limit+1)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", "", false, fmt.Errorf("failed to read file: %w", err)
	}

	truncated := false
	if n > limit {
		truncated = true
		n = limit
	}

	return path, string(buf[:n]), truncated, nil
}

// ListFiles lists files in the given path inside the session workspace.
func (m *Manager) ListFiles(sessionID, path string, recursive bool) ([]FileEntry, error) {
	unlock := m.LockSession(sessionID)
	defer unlock()

	target, err := m.ResolvePath(sessionID, path)
	if err != nil {
		return nil, err
	}

	wsDir, err := m.SessionDir(sessionID)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("failed to stat path: %w", err)
	}

	var entries []FileEntry
	if !info.IsDir() {
		rel, _ := filepath.Rel(wsDir, target)
		return []FileEntry{{
			Path: filepath.ToSlash(rel),
			Type: "file",
			Size: info.Size(),
		}}, nil
	}

	if !recursive {
		dirEntries, err := os.ReadDir(target)
		if err != nil {
			return nil, fmt.Errorf("failed to read dir: %w", err)
		}
		for _, de := range dirEntries {
			info, err := de.Info()
			if err != nil {
				continue
			}
			full := filepath.Join(target, de.Name())
			rel, _ := filepath.Rel(wsDir, full)
			typ := "file"
			var size int64
			if de.IsDir() {
				typ = "dir"
			} else {
				size = info.Size()
			}
			entries = append(entries, FileEntry{
				Path: filepath.ToSlash(rel),
				Type: typ,
				Size: size,
			})
		}
		return entries, nil
	}

	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == target {
			return nil
		}
		rel, err := filepath.Rel(wsDir, p)
		if err != nil {
			return nil
		}
		typ := "file"
		var size int64
		if d.IsDir() {
			typ = "dir"
		} else {
			if info, err := d.Info(); err == nil {
				size = info.Size()
			}
		}
		entries = append(entries, FileEntry{
			Path: filepath.ToSlash(rel),
			Type: typ,
			Size: size,
		})
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	return entries, nil
}

// ResetWorkspace clears all files and subdirectories in the session workspace.
func (m *Manager) ResetWorkspace(sessionID string, confirm bool) (string, error) {
	if !confirm {
		return "", ErrResetNotConfirmed
	}

	unlock := m.LockSession(sessionID)
	defer unlock()

	wsDir, err := m.SessionDir(sessionID)
	if err != nil {
		return "", err
	}

	entries, err := os.ReadDir(wsDir)
	if err != nil {
		return "", fmt.Errorf("failed to read session dir for reset: %w", err)
	}

	for _, e := range entries {
		p := filepath.Join(wsDir, e.Name())
		if err := os.RemoveAll(p); err != nil {
			return "", fmt.Errorf("failed to remove %q: %w", p, err)
		}
	}

	return m.SanitizeSessionID(sessionID), nil
}
