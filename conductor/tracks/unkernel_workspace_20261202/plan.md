# Implementation Plan: Pure-Go Persistent Filesystem Workspace Sandbox (`unkernel_workspace_20261202`)

## Phase 1: Session-Scoped Workspace Manager & Sandboxed Runner (`pkg/workspace`)
- [ ] Task: Implement Session Workspace Manager (`/pkg/workspace/manager.go`)
    - [ ] Write unit tests in `/pkg/workspace/manager_test.go` for session ID sanitization, per-session mutex serialization, path-jail traversal rejection (`..`, absolute paths, symlinks), atomic file writes/appends, bounded reads with truncation flags, recursive directory listing, and workspace reset.
    - [ ] Implement `Manager` with configurable `WorkspaceRoot` (default `./data/workspaces` or `WORKSPACE_ROOT`), per-session `sync.Mutex` map, `SanitizeSessionID`, and `ResolvePath` with `filepath.Clean`, `filepath.Rel`, and `filepath.EvalSymlinks` ancestor checks.
    - [ ] Implement `WriteFile` (atomic temp-file + `Sync()` + `Rename` for overwrite, `O_APPEND` + `Sync()` for append), `ReadFile` (bounded UTF-8 read + `truncated` indicator), `ListFiles` (flat and recursive entry listing), and `ResetWorkspace` (requiring `confirm: true`).
- [ ] Task: Implement Pluggable Command Runner (`/pkg/workspace/runner.go`)
    - [ ] Write unit tests in `/pkg/workspace/runner_test.go` covering command execution in session workspace directory, exit code capture, timeout enforcement (`15s` default, `60s` max), minimal environment isolation (`PATH`, `HOME`, `TMPDIR`), and stdout/stderr `1 MiB` truncation limits.
    - [ ] Define `Runner` interface (`Run(ctx context.Context, req RunRequest) (*RunResult, error)`) and implement `ExecRunner` using `exec.CommandContext` (`sh -c`), bounded output capture buffers, and duration measurement (`duration_ms`).

## Phase 2: ADK `workspace` Tool Registration & Framework Wiring
- [ ] Task: Register `workspace` Tool Type (`/pkg/workspace/tool.go`)
    - [ ] Write unit and registry integration tests in `/pkg/workspace/tool_test.go` verifying YAML decoding for `type: workspace` with `op: run_shell | write_file | read_file | list_files | reset_workspace` and execution via ADK `agent.Context` (`SessionID()`).
    - [ ] Implement `WorkspaceToolConfig` and `workspaceToolCreator` registered via `registry.RegisterToolType("workspace", workspaceToolCreator)` with shared `Manager` instances keyed by `workspace_root`.
    - [ ] Implement the 5 typed ADK `functiontool` handlers (`run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`) returning exact structured JSON outputs defined in the specification.
- [ ] Task: Enhance Single-Prompt CLI & Session Persistence in `/main.go`
    - [ ] Add `-session` (default `"default-session"`) and `-verbose` flags to `/main.go`, and wrap the root context with `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`.
    - [ ] Update `-run` single-prompt mode in `/main.go` to build the configured `SessionService` via `reg.BuildLauncherConfig(ctx)`, get or create the session matching `-session <id>`, and execute the agent turn via ADK `runner.New` so conversation history and workspace state persist across CLI invocations.
    - [ ] Blank-import `_ "github.com/innomon/agentic/pkg/workspace"` in `/main.go`.
    - [ ] Verify with `go build ./...` and `go test ./...`.

## Phase 3: Unkernel Example, Smoke Test & Documentation (`/examples/unkernel/`)
- [ ] Task: Create Unkernel YAML Configuration & Adapted Docs (`/examples/unkernel/`)
    - [ ] Create `/examples/unkernel/config.yaml` configuring `gemini` (`${GEMINI_MODEL:-gemini-2.5-flash}`), `sqlite-p2p` session persistence (`./data/adk-sessions/sessions.db`), the 5 `workspace` tools (`run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`), and `root_agent: persistent_go_fs_agent`.
    - [ ] Update `/examples/unkernel/pure_go_adk_agent_with_persistent_filesystem_sandbox_specification.md` and create `/examples/unkernel/README.md` to reflect the `agentic` YAML-driven architecture, CLI commands, and workspace tool configuration.
    - [ ] Update root `/AGENTS.md` and `/conductor/product.md` / `/conductor/tech-stack.md` to document the `workspace` tool type and persistent filesystem sandbox.
- [ ] Task: Create and Verify End-to-End Smoke Test (`/examples/unkernel/smoke-test.sh`)
    - [ ] Create executable `/examples/unkernel/smoke-test.sh` testing: (1) Multi-tool loop within `session-alpha`, (2) Cross-session persistence resuming `session-alpha` in a new process, and (3) Session isolation in `session-beta`.
    - [ ] Run `go build ./...`, `go vet ./...`, `go test ./...`, and validate `/examples/unkernel/smoke-test.sh`.
