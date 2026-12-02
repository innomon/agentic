# Specification: Pure-Go Persistent Filesystem Workspace Sandbox for Agentic (`pkg/workspace` & `examples/unkernel`)

## 1. Overview
Adapt the standalone specification in `/examples/unkernel/pure_go_adk_agent_with_persistent_filesystem_sandbox_specification.md` into `agentic`'s YAML-driven multi-agent framework (`google.golang.org/adk/v2`). Instead of a separate standalone binary or Node.js sidecar, this track introduces:
1. A reusable `pkg/workspace` package providing a session-scoped persistent filesystem workspace manager, strict path-jail validation, atomic file operations, a pluggable command execution runner, and an ADK `workspace` tool type (`run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`).
2. Enhanced single-prompt CLI execution in `/main.go` (`-run`, `-session`, `-verbose`) backed by ADK's `runner.Runner` and the configured `SessionService` (such as `sqlite-p2p`), plus graceful `SIGINT`/`SIGTERM` signal handling.
3. A complete, runnable `/examples/unkernel/` use-case with `config.yaml`, `README.md`, and an end-to-end `smoke-test.sh` verification script.

## 2. Functional Requirements

### 2.1 Session-Scoped Workspace Manager (`/pkg/workspace/manager.go`)
- **Session ID Sanitization**:
  - Sanitize any `session_id` (resolved from `agent.Context.SessionID()`, falling back to `"default-session"` if empty) into a safe directory segment allowing `[A-Za-z0-9_-]`, replacing other characters with `_`, and rejecting empty strings after trimming.
- **Directory Layout**:
  - Store each session's persistent files under `<workspace_root>/<sanitized-session-id>/` (configurable via YAML `workspace_root` or `WORKSPACE_ROOT` env var, defaulting to `./data/workspaces`).
- **Per-Session Concurrency Lock**:
  - Maintain a per-`session_id` `sync.Mutex` (managed under a global map mutex) so filesystem and command operations within the same session are serialized safely while different sessions execute concurrently.
- **Strict Path Jail (`ResolvePath(sessionID, relPath string)`)**:
  - Treat empty or `"."` paths as the session workspace root.
  - Clean paths with `filepath.Clean`, strip leading `/` so logical workspace paths like `"/calc.py"` or `"calc.py"` resolve inside the session workspace root, and verify via `filepath.Rel` that the target neither equals `".."` nor begins with `".."` + separator.
  - Evaluate symlinks (`filepath.EvalSymlinks`) on existing ancestor paths to prevent symlink escapes outside `<workspace_root>/<sanitized-session-id>/`.
- **Atomic File Writes & Bounded Reads**:
  - `WriteFile`: Create parent directories (`0o755`), write to a temporary file in the target directory, `f.Sync()`, close, and atomically `os.Rename` to the target path (or open with `O_APPEND|O_CREATE|O_WRONLY` + `f.Sync()` when `append: true`).
  - `ReadFile`: Read UTF-8 content up to `max_bytes` (default `262144` / 256 KiB, max `1048576` / 1 MiB) and report `truncated: true` if file size exceeds the limit.
  - `ListFiles`: List directory entries (flat or `recursive: true`), returning relative workspace `path`, `type` (`"file"` or `"dir"`), and `size`.
  - `ResetWorkspace`: Require `confirm: true`, remove all contents inside `<workspace_root>/<sanitized-session-id>/` while preserving the directory itself and keeping the ADK session record intact.

### 2.2 Pluggable Sandboxed Command Runner (`/pkg/workspace/runner.go`)
- Define a `Runner` interface (`Run(ctx context.Context, req RunRequest) (*RunResult, error)`) so alternative isolation backends (`wazero` WASI, `mvdan.cc/sh/v3/interp`, microVM) can be plugged in without changing tool contracts.
- Provide `ExecRunner` (`os/exec` with `sh -c`) as the default implementation:
  - Enforce bounded timeout via `context.WithTimeout` (default `15s`, max `60s`, configurable in YAML and per-call `timeout_ms`).
  - Set `cmd.Dir` to the session workspace root (or validated subdirectory) and construct an explicit minimal environment (`PATH`, `HOME=<workspace>`, `TMPDIR=<workspace>/.tmp`, plus any explicitly configured `env` vars from YAML) so host secrets (like `GOOGLE_API_KEY`) are not leaked into child processes unless explicitly allowed.
  - Capture `stdout` and `stderr` using bounded buffers (max `1 MiB` each), flagging `truncated: true` if either stream exceeds the cap, recording `exit_code` (handling `*exec.ExitError`), and measuring `duration_ms`.

### 2.3 ADK Tool Registration (`/pkg/workspace/tool.go`)
- Register tool type `"workspace"` via `registry.RegisterToolType("workspace", workspaceToolCreator)` and blank-import `_ "github.com/innomon/agentic/pkg/workspace"` in `/main.go`.
- YAML configuration schema for `"workspace"` tools:
  ```yaml
  tools:
    run_shell:
      type: workspace
      op: run_shell # run_shell | write_file | read_file | list_files | reset_workspace
      workspace_root: ./data/workspaces
      default_timeout: 15s
      max_timeout: 60s
      max_output_bytes: 1048576
  ```
- Implement typed ADK `functiontool` handlers for all 5 operations matching the specification input/output schemas:
  1. `run_shell` (`command`, `timeout_ms`) -> `stdout`, `stderr`, `exit_code`, `duration_ms`, `truncated`
  2. `write_file` (`path`, `content`, `append`) -> `path`, `bytes_written`
  3. `read_file` (`path`, `max_bytes`) -> `path`, `content`, `truncated`
  4. `list_files` (`path`, `recursive`) -> `entries` (`[]Entry{path, type, size}`)
  5. `reset_workspace` (`confirm`) -> `status`, `session_id`

### 2.4 Session-Aware Single-Prompt CLI Mode (`/main.go`)
- Add `-session` flag (default `"default-session"`, also supporting `--session` via standard Go `flag` parsing) and `-verbose` flag (default `false`) to `/main.go`.
- Wire `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` in `/main.go` for graceful shutdown of in-flight commands and ADK runs.
- Update the `*runMsg != ""` execution path in `/main.go` so that instead of bypassing `SessionService` via `root.Run(reg)`, it:
  1. Builds the launcher configuration (`reg.BuildLauncherConfig(ctx)`) to initialize the configured `SessionService` (e.g., `sqlite-p2p` persisted on disk) and `MemoryService`.
  2. Ensures the target session (`*sessionFlag`) exists in `SessionService` (fetching via `Get` or creating via `Create`).
  3. Executes the prompt through ADK's `runner.New(runner.Config{...})` with the specified `SessionID`, printing tool call/response traces when `-verbose` is enabled and printing final assistant text output.

### 2.5 Example Configuration, Documentation & Smoke Test (`/examples/unkernel/`)
- `/examples/unkernel/config.yaml`:
  - Configure `gemini` model (`${GEMINI_MODEL:-gemini-2.5-flash}`), `sqlite-p2p` session provider (`./data/adk-sessions/sessions.db`), all 5 `workspace` tools (`run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`), and `root_agent: persistent_go_fs_agent` with the system instructions from Section 6.1 of the specification.
- `/examples/unkernel/smoke-test.sh`:
  - Executable bash script verifying all 3 end-to-end scenarios against `./agentic`:
    1. Multi-tool loop within `session-alpha` (create script, run via `run_shell` to produce `result.txt`, verify files on disk under `./data/workspaces/session-alpha/`).
    2. Cross-session persistence in a new `./agentic` process resuming `-session session-alpha` (read `result.txt`, compute next value, write `result-v2.txt`, assert contents).
    3. Session isolation in a new `./agentic` process with `-session session-beta` (verify `result.txt` does not exist in `session-beta`).
- `/examples/unkernel/README.md` & `/examples/unkernel/pure_go_adk_agent_with_persistent_filesystem_sandbox_specification.md`:
  - Document architecture, YAML configuration, CLI flags, environment variables, and verification steps adapted for `agentic`.

## 3. Non-Functional Requirements
- **Pure Go**: Zero Node.js or external sidecar dependencies.
- **Security**: Strict path-traversal and symlink-escape prevention; bounded command timeouts and output buffers; sanitized child process environment.
- **Compatibility**: Existing `agentic` tests (`go test ./...`), configurations, and launchers (`console`, `web`, `ahp`, `openclaw`) remain backward-compatible.

## 4. Acceptance Criteria
1. Unit tests in `/pkg/workspace` cover session sanitization, path-jail traversal/symlink rejection, atomic writes/appends, bounded reads, recursive file listing, workspace reset, per-session locking, and command runner timeouts/truncation/exit codes.
2. `go build ./...`, `go vet ./...`, and `go test ./...` pass with zero errors.
3. Running `/examples/unkernel/smoke-test.sh` passes all three verification checks (multi-tool loop, cross-session persistence, and session isolation).
4. `/AGENTS.md` and `/examples/unkernel/README.md` document the `workspace` tool type and CLI usage.

## 5. Out of Scope
- Node.js sidecar or external container daemon orchestration.
- Network firewalling at the OS kernel level (beyond environment sanitization and working-directory path jailing).
