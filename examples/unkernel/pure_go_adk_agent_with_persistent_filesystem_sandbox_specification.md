# Specification: Runnable Pure-Go `llmagent` Loop with Persistent Filesystem State (`google.golang.org/adk/v2`)

The idea is to create a lightweight sandboxed linux environment for secure shell commands execution
by adapting [**`unkernel`**](https://github.com/pithings/unkernel) within this project's agentic framework.

## 1. Objective & Scope

Build a runnable, single-language Go system (no Node.js sidecar required) embeds **`unkernel`** (Linux compiled to WebAssembly with JSPI, running unmodified `aarch64` userland binaries) to execute shell commands, scripts, and file operations inside an isolated Linux guest.


where:

1. A **Go service** uses the **Google Agent Development Kit for Go (`google.golang.org/adk/v2`)** and an **`llmagent`** reasoning/tool loop to execute multi-step tasks and maintain multi-turn session state.

2. Go-native `functiontool` tools operate on a **session-scoped persistent workspace** (with an optional isolated execution runner such as a Go-native shell interpreter/sandbox or `wazero` WASI runner) so filesystem state persists:

   * **Across multiple tool calls** within a single `llmagent` execution loop, and

   * **Across separate sessions** (including across process restarts), keyed by `session_id`.

3. **Filesystem state persists** both:
   - **Across multiple tool calls** within a single `llmagent` execution loop, and
   - **Across separate sessions** (including across process restarts), keyed by `session_id` (and optional `workspace_id`).

The specification is designed so a coding agent can implement, run, and verify the entire system cleanly without guesswork.

The specification is designed so a coding agent can implement, run, and verify the entire system cleanly in pure Go.

## 2. Architectural Overview

### 2.1 High-Level Topology

```
+-----------------------------------------------------------------------+
|                        Single Go Host Process                         |
|                                                                       |
|  +-----------------------------------------------------------------+  |
|  | ADK Launcher / Runner (`google.golang.org/adk/v2`)              |  |
|  | - `llmagent` tool loop                                          |  |
|  | - Session & conversation state (`--session <id>`)               |  |
|  +--------------------------------+--------------------------------+  |
|                                   |                                   |
|                                   v                                   |
|  +-----------------------------------------------------------------+  |
|  | Go `functiontool` Suite                                         |  |
|  |  - `run_shell`       (sandboxed command/script runner in ws)    |  |
|  |  - `write_file`      (create/overwrite/append in ws)           |  |
|  |  - `read_file`       (bounded UTF-8 read from ws)              |  |
|  |  - `list_files`      (tree/entry listing in ws)                |  |
|  |  - `reset_workspace` (clear ws while keeping session record)     |  |
|  +--------------------------------+--------------------------------+  |
|                                   |                                   |
|                                   v                                   |
|  +-----------------------------------------------------------------+  |
|  | Per-Session Workspace & Concurrency Manager                     |  |
|  | - Per-`session_id` mutex / serialization lock                  |  |
|  | - Strict path jail (`filepath.Rel` / symlink & traversal check)  |  |
|  | - `sync` / atomic write semantics for durability across calls     |  |
|  +--------------------------------+--------------------------------+  |
|                                   |                                   |
|                                   v                                   |
|  +-----------------------------------------------------------------+  |
|  | Host Persistent Storage (`./data/`)                             |  |
|  | - `./data/workspaces/<sanitized-session-id>/` (canonical files) |  |
|  | - `./data/adk-sessions/` (session/run metadata)                 |  |
|  +-----------------------------------------------------------------+  |
+-----------------------------------------------------------------------+
```

### 2.2 Why Pure Go (Dropping Node.js)?

* **No Cross-Process IPC or Sidecar Lifecycle**: Eliminates HTTP/JSON bridging, port management, and dual-process health/shutdown coordination between Go and Node.js.

* **Direct, Synchronous Filesystem Persistence**: Every tool call reads/writes directly to `./data/workspaces/<session-id>/` under a per-session lock with strict path-jail validation—so state is immediately durable across tool calls and across separate Go invocations/sessions.

* **Optional Isolation Upgrade Path**: If stricter process/syscall/Wasm isolation is desired without introducing Node.js, the `run_shell` backend can be swapped behind a Go interface to use an isolated runner (e.g., `wazero` with WASI filesystem preopens, `mvdan.cc/sh/v3/interp`, or container/microVM CLI) while keeping the exact same `functiontool` contracts and `./data/workspaces/<session-id>/` persistence layout.

## 3. Repository & Directory Structure

The coding agent should generate the following structure:

```
adk-go-persistent-fs/
├── README.md
├── go.mod
├── go.sum
├── .env.example
├── cmd/
│   └── agent/
│       └── main.go                 # ADK launcher, CLI flags (--session, --prompt, --verbose), & session wiring
├── internal/
│   ├── workspace/
│   │   ├── manager.go              # Per-session lock, workspace creation/reset, path-jail resolution, sync
│   │   └── runner.go               # Sandboxed command/script execution inside the session workspace
│   └── tools/
│       └── fs_tools.go             # ADK FunctionTools: run_shell, write_file, read_file, list_files, reset_workspace
├── data/                           # Runtime-generated (gitignored)
│   ├── adk-sessions/               # Persisted ADK session metadata/state
│   └── workspaces/                 # Per-session persisted filesystem directories
└── scripts/
    └── smoke-test.sh               # End-to-end verification across tool calls & sessions
```

## 4. Runtime & Dependency Requirements

### 4.1 Prerequisites

* **Go**: `1.23+` (or `1.26+` as required by the installed `google.golang.org/adk/v2` release)

* **Gemini API Key**: `GOOGLE_API_KEY` environment variable set

### 4.2 Go Dependencies (`go.mod`)

* `google.golang.org/adk/v2` (latest `v2.x` release)

* `google.golang.org/genai` (compatible with `google.golang.org/adk/v2`)

* Standard library (`context`, `encoding/json`, `errors`, `flag`, `fmt`, `io`, `io/fs`, `os`, `os/exec`, `os/signal`, `path/filepath`, `regexp`, `strings`, `sync`, `syscall`, `time`)

*(Note: During implementation, the coding agent must inspect the exact installed exports of `google.golang.org/adk/v2` in the target environment and adapt minor type names/signatures cleanly while preserving all behavioral contracts in this specification.)*

## 5. Persistent Workspace & Runner Specification (`internal/workspace/`)

### 5.1 Session Sanitization & Layout

* Sanitize any `session_id` into a safe directory segment (e.g., allow `[A-Za-z0-9_-]`, replace other characters with `_`, and reject empty strings after trimming).

* Store each session's persistent files under `./data/workspaces/<sanitized-session-id>/` (configurable via `WORKSPACE_ROOT`, defaulting to `./data/workspaces`).

* Maintain a per-`session_id` `sync.Mutex` (created under a global map mutex) so operations within the same session are serialized safely while different sessions can proceed concurrently.

### 5.2 Strict Path Jail & Atomic Writes

* **Path Jail (`ResolvePath(sessionID, relPath string)`)**:

  * Treat empty or `"."` paths as the workspace root.

  * Clean the path with `filepath.Clean`, strip any leading `/` so logical workspace paths like `"/calc.py"` or `"calc.py"` map inside the session's workspace root, and verify via `filepath.Rel` that the resolved path neither equals `".."` nor starts with `".."` + separator.

  * Also resolve symlinks (`filepath.EvalSymlinks`) on existing ancestor paths so symlinks inside a workspace cannot escape `./data/workspaces/<session-id>/`.

* **Atomic Write & Sync**:

  * For `WriteFile`, create parent directories (`os.MkdirAll(..., 0o755)`), write to a temporary file in the same directory, sync (`f.Sync()`), close, and atomically `os.Rename` to the target path (or append directly with `f.Sync()` when `append: true`).

### 5.3 Sandboxed Command Execution (`RunShell`)

* Execute commands with `exec.CommandContext(ctx, ...)` where `ctx` enforces a bounded timeout (default `15s`, max `60s`).

* Set `cmd.Dir` to the session's workspace directory (or a valid subdirectory inside it), and pass a minimal, explicit environment (`PATH`, `HOME`, `TMPDIR` scoped inside the workspace or temp dir) rather than blindly leaking sensitive host secrets.

* Capture `stdout` and `stderr` with bounded byte limits (e.g., max `1 MiB` each, marking truncation clearly if exceeded), record `exit_code` (handling `*exec.ExitError`), and measure `duration_ms`.

## 6. Go + ADK (`google.golang.org/adk/v2`) Agent Specification

### 6.1 `llmagent` Configuration

Configure an `llmagent.New(llmagent.Config{...})` with:

* **Name**: `"persistent_go_fs_agent"`

* **Model**: Gemini model initialized via `gemini.NewModel(ctx, modelName, &genai.ClientConfig{APIKey: apiKey})` (defaulting to `gemini-2.5-flash` or configurable via `GEMINI_MODEL`).

* **Description**: Concise summary stating the agent executes commands and manages persistent files inside a session-scoped workspace across tool calls and sessions.

* **Instruction**: Clear system instructions guiding the `llmagent` loop to:

  1. Always treat the session workspace root as the working directory for project files, scripts, and outputs.

  2. Chain multiple tool calls in a single turn when helpful (e.g., `write_file` -> `run_shell` -> `read_file` to verify output).

  3. Rely on workspace files persisting across turns and across separate sessions with the same `--session` ID.

  4. Report exact relative/workspace paths, command exit codes, and observed outputs accurately.

* **Tools**: Register all five tools as ADK `functiontool` tools:

  1. `run_shell` (`command`, `timeout_ms`) -> `stdout`, `stderr`, `exit_code`, `duration_ms`, `truncated`

  2. `write_file` (`path`, `content`, `append`) -> `path`, `bytes_written`

  3. `read_file` (`path`, `max_bytes`) -> `path`, `content`, `truncated`

  4. `list_files` (`path`, `recursive`) -> `entries` (`path`, `type`, `size`)

  5. `reset_workspace` (`confirm`) -> `status`, `session_id`

### 6.2 Session & State Persistence Across Sessions

* **Session Identity**: Accept `--session <id>` (defaulting to `"default-session"`).

* **Durable Session Storage**: Persist ADK session/run state under `./data/adk-sessions/` (configurable via `SESSION_ROOT`) and tie workspace persistence to the same `<id>` so resuming `--session <id>` in a new process preserves both conversation context and workspace files.

### 6.3 Execution Modes in `cmd/agent/main.go`

Support both:

1. **Single-Prompt CLI Mode** (for scripts and automated smoke tests):

   * Example: `go run ./cmd/agent --session demo-1 --prompt "Create counter.txt with 1, run a shell command to increment it to 2, and print it."`

   * Runs the `llmagent` loop to completion, prints the final assistant response (and tool call trace when `--verbose` is set), and exits `0` on success or non-zero on failure.

2. **ADK Launcher Mode**:

   * Wire `launcher` (`full.NewLauncher()`) when no non-interactive `--prompt` override is used so standard ADK launcher subcommands/modes remain available.

## 7. End-to-End Verification Scenarios (`scripts/smoke-test.sh`)

The coding agent must provide `scripts/smoke-test.sh` (without starting any Node.js server) that runs three concrete checks against the Go binary:

1. **Multi-Tool Loop Within One Session (`session-alpha`)**:

   * Prompt asks the agent to write a script (e.g., `calc.py` or `calc.sh`) in the workspace, run it via `run_shell` to produce `result.txt`, and verify its contents.

   * Assert exit code `0` and that both `calc.py`/`calc.sh` and `result.txt` exist under `./data/workspaces/session-alpha/`.

2. **Cross-Session Persistence (`session-alpha` resumed in a new process)**:

   * Run a second Go process with `--session session-alpha` asking the agent to read `result.txt`, compute the next value, and write `result-v2.txt`.

   * Assert `result-v2.txt` is created and reflects the value from `result.txt`.

3. **Session Isolation (`session-beta`)**:

   * Run a Go process with `--session session-beta` asking whether `result.txt` exists in the workspace.

   * Assert `session-beta` does **not** contain `result.txt`.

## 8. Error Handling, Security & Operational Constraints

* **Fail Fast on Missing Prerequisites**: If `GOOGLE_API_KEY` is unset or empty, exit immediately with a clear error message.

* **Path Traversal & Symlink Escape Prevention**: Reject any file path that resolves outside `./data/workspaces/<sanitized-session-id>/`.

* **Graceful Shutdown**: Handle `SIGINT` and `SIGTERM` via `signal.NotifyContext` so in-flight commands and ADK runs cancel cleanly without leaving stray child processes.

* **Bounded Output & Timeouts**: Enforce command timeouts and stdout/stderr/file-read byte caps.

## 9. Deliverables Checklist for the Coding Agent

Before finishing, the coding agent must verify:

1. `go build ./...` and `go vet ./...` succeed cleanly with zero Node.js dependencies.

2. `scripts/smoke-test.sh` runs end-to-end and passes all three persistence and session-isolation checks.

3. `README.md` documents setup, environment variables, architecture, and run commands clearly.

---

## 10. Adaptation within the Agentic ADK-Go Framework

In this repository, the specification has been directly adapted into the YAML-driven `agentic` framework:

- **Workspace Manager & Path Jail**: Implemented in [`pkg/workspace/manager.go`](/pkg/workspace/manager.go) (`ResolvePath`, atomic `WriteFile`, `ReadFile`, `ListFiles`, `ResetWorkspace`).
- **Sandboxed Command Runner**: Implemented in [`pkg/workspace/runner.go`](/pkg/workspace/runner.go) with process-group signal termination and timeout management.
- **Config-Driven Tool Factory**: Registered as the `workspace` tool type in [`pkg/workspace/tool.go`](/pkg/workspace/tool.go), supporting operations `run_shell`, `write_file`, `read_file`, `list_files`, and `reset_workspace`.
- **CLI Runner**: [`main.go`](/main.go) supports `-session <id>`, `-verbose`, and executes prompt turns via ADK's `runner.New` with session persistence (`sqlite-p2p`).
- **Runnable Example**: Located in [`examples/unkernel/`](/examples/unkernel/) with [`config.yaml`](/examples/unkernel/config.yaml), [`smoke-test.sh`](/examples/unkernel/smoke-test.sh), and [`README.md`](/examples/unkernel/README.md).
