package workspace

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/innomon/agentic/pkg/registry"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

var (
	mgrMu       sync.Mutex
	mgrRegistry = make(map[string]*Manager)
)

// GetOrCreateManager returns or creates a Manager for the specified workspace root.
func GetOrCreateManager(root string) *Manager {
	mgrMu.Lock()
	defer mgrMu.Unlock()

	mgr := NewManager(root)
	key := mgr.Root()
	if existing, ok := mgrRegistry[key]; ok {
		return existing
	}
	mgrRegistry[key] = mgr
	return mgr
}

// WorkspaceToolConfig defines YAML configuration for a workspace tool.
type WorkspaceToolConfig struct {
	registry.ToolBase `yaml:",inline"`
	Op                string            `yaml:"op"` // run_shell | write_file | read_file | list_files | reset_workspace
	WorkspaceRoot     string            `yaml:"workspace_root"`
	DefaultTimeout    string            `yaml:"default_timeout"`
	MaxTimeout        string            `yaml:"max_timeout"`
	MaxOutputBytes    int               `yaml:"max_output_bytes"`
	MaxReadBytes      int               `yaml:"max_read_bytes"`
	Env               map[string]string `yaml:"env"`
}

type RunShellArgs struct {
	Command   string `json:"command" jsonschema:"Shell command or script to execute inside the workspace"`
	TimeoutMS int    `json:"timeout_ms,omitempty" jsonschema:"Optional execution timeout in milliseconds (max 60000)"`
}

type WriteFileArgs struct {
	Path    string `json:"path" jsonschema:"Workspace-relative path of the file to write"`
	Content string `json:"content" jsonschema:"UTF-8 text content to write"`
	Append  bool   `json:"append,omitempty" jsonschema:"If true, append content instead of atomically overwriting"`
}

type WriteFileResult struct {
	Path         string `json:"path"`
	BytesWritten int    `json:"bytes_written"`
}

type ReadFileArgs struct {
	Path     string `json:"path" jsonschema:"Workspace-relative path of the file to read"`
	MaxBytes int    `json:"max_bytes,omitempty" jsonschema:"Optional maximum bytes to read (default 262144, max 1048576)"`
}

type ReadFileResult struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}

type ListFilesArgs struct {
	Path      string `json:"path,omitempty" jsonschema:"Workspace-relative directory path to list (default '.')"`
	Recursive bool   `json:"recursive,omitempty" jsonschema:"If true, list files recursively"`
}

type ListFilesResult struct {
	Entries []FileEntry `json:"entries"`
}

type ResetWorkspaceArgs struct {
	Confirm bool `json:"confirm" jsonschema:"Must be set to true to confirm wiping all files in the session workspace"`
}

type ResetWorkspaceResult struct {
	Status    string `json:"status"`
	SessionID string `json:"session_id"`
}

func workspaceToolCreator(_ context.Context, name string, cfg *WorkspaceToolConfig, _ registry.SandboxRegistry) (tool.Tool, error) {
	mgr := GetOrCreateManager(cfg.WorkspaceRoot)
	runner := NewExecRunner()

	op := cfg.Op
	if op == "" {
		op = name
	}

	description := cfg.Description
	if description == "" {
		description = fmt.Sprintf("Workspace tool for %s", op)
	}

	defaultTimeout := DefaultCommandTimeout
	if cfg.DefaultTimeout != "" {
		if d, err := time.ParseDuration(cfg.DefaultTimeout); err == nil && d > 0 {
			defaultTimeout = d
		}
	}

	maxTimeout := MaxCommandTimeout
	if cfg.MaxTimeout != "" {
		if d, err := time.ParseDuration(cfg.MaxTimeout); err == nil && d > 0 {
			maxTimeout = d
		}
	}

	maxOutputBytes := cfg.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = DefaultMaxOutputBytes
	}

	maxReadBytes := cfg.MaxReadBytes
	if maxReadBytes <= 0 {
		maxReadBytes = DefaultMaxReadBytes
	}

	switch op {
	case "run_shell":
		return functiontool.New(functiontool.Config{
			Name:        name,
			Description: description,
		}, func(ctx agent.Context, args RunShellArgs) (any, error) {
			sID := ctx.SessionID()
			wsDir, err := mgr.SessionDir(sID)
			if err != nil {
				return nil, err
			}

			timeout := defaultTimeout
			if args.TimeoutMS > 0 {
				d := time.Duration(args.TimeoutMS) * time.Millisecond
				if d > maxTimeout {
					d = maxTimeout
				}
				timeout = d
			}

			unlock := mgr.LockSession(sID)
			defer unlock()

			res, err := runner.Run(ctx, RunRequest{
				Command:        args.Command,
				WorkspaceDir:   wsDir,
				Timeout:        timeout,
				MaxOutputBytes: maxOutputBytes,
				Env:            cfg.Env,
			})
			if err != nil {
				return nil, err
			}
			return res, nil
		})

	case "write_file":
		return functiontool.New(functiontool.Config{
			Name:        name,
			Description: description,
		}, func(ctx agent.Context, args WriteFileArgs) (any, error) {
			sID := ctx.SessionID()
			writtenPath, n, err := mgr.WriteFile(sID, args.Path, args.Content, args.Append)
			if err != nil {
				return nil, err
			}
			return WriteFileResult{
				Path:         writtenPath,
				BytesWritten: n,
			}, nil
		})

	case "read_file":
		return functiontool.New(functiontool.Config{
			Name:        name,
			Description: description,
		}, func(ctx agent.Context, args ReadFileArgs) (any, error) {
			sID := ctx.SessionID()
			limit := args.MaxBytes
			if limit <= 0 {
				limit = maxReadBytes
			}
			rPath, content, truncated, err := mgr.ReadFile(sID, args.Path, limit)
			if err != nil {
				return nil, err
			}
			return ReadFileResult{
				Path:      rPath,
				Content:   content,
				Truncated: truncated,
			}, nil
		})

	case "list_files":
		return functiontool.New(functiontool.Config{
			Name:        name,
			Description: description,
		}, func(ctx agent.Context, args ListFilesArgs) (any, error) {
			sID := ctx.SessionID()
			p := args.Path
			if p == "" {
				p = "."
			}
			entries, err := mgr.ListFiles(sID, p, args.Recursive)
			if err != nil {
				return nil, err
			}
			return ListFilesResult{
				Entries: entries,
			}, nil
		})

	case "reset_workspace":
		return functiontool.New(functiontool.Config{
			Name:        name,
			Description: description,
		}, func(ctx agent.Context, args ResetWorkspaceArgs) (any, error) {
			sID := ctx.SessionID()
			clearedID, err := mgr.ResetWorkspace(sID, args.Confirm)
			if err != nil {
				return nil, err
			}
			return ResetWorkspaceResult{
				Status:    "reset_complete",
				SessionID: clearedID,
			}, nil
		})

	default:
		return nil, fmt.Errorf("unknown workspace tool op: %q", op)
	}
}

func init() {
	registry.RegisterToolType("workspace", workspaceToolCreator)
}
