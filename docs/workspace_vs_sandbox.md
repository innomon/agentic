# Architecture Comparison: Workspace Sandbox vs. VM Sandbox

This document compares and clarifies the relationship between the two sandboxing systems available in the `agentic` ADK-Go framework:

1. **Unkernel Persistent Filesystem Sandbox** (`/pkg/workspace`)
2. **VM Sandbox Framework** (`/pkg/sandbox`)

Both mechanisms share the same core security philosophy—strictly bounded execution, explicit isolation, and prevention of host system leakage—while serving complementary roles at different layers of the execution stack.

---

## 1. High-Level Comparison Matrix

| Dimension | **VM Sandbox Framework** (`/pkg/sandbox`) | **Unkernel Filesystem Sandbox** (`/pkg/workspace`) |
| :--- | :--- | :--- |
| **Primary Domain** | **In-process language interpreter VMs** (QuickJS, Starlark, Prolog, GnoVM) | **OS-level shell execution & persistent filesystem sandbox** (`sh -c`, file I/O) |
| **Tool Type in YAML** | `type: sandbox` | `type: workspace` (ops: `run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`) |
| **Execution Model** | In-process VM evaluation via `SandboxVM.Run(ctx, code)` | Sandboxed command execution with process-group isolation (`Setpgid: true`) |
| **Filesystem State** | **Ephemeral & in-memory** (no direct host disk access by default) | **Persistent & session-scoped** (`./data/workspaces/<sanitized-session-id>/`) |
| **State Lifespan** | Bound to the in-memory `Registry` / `SandboxManager` | Persists across tool turns, CLI invocations, and process restarts |
| **Host Tool Access** | Embedded scripts can call back into ADK tools via `HostContext.CallTool` | Agent invokes workspace tools via standard ADK `functiontool` contracts |
| **Primary Use Cases** | Deterministic calculations, logic queries, DSL evaluation, pure-code transforms | Shell scripting, multi-file codebases, compilation, artifacts, data pipelines |

---

## 2. Detailed Lifecycle Comparison

```
+-----------------------------------------------------------------------------------------+
|                                     AGENTIC ENGINE                                      |
+-----------------------------------------------------------------------------------------+
       |                                                                |
       | (type: sandbox)                                                | (type: workspace)
       v                                                                v
+-----------------------------+                  +----------------------------------------+
|      pkg/sandbox (VM)       |                  |        pkg/workspace (Unkernel)        |
+-----------------------------+                  +----------------------------------------+
| 1. LOADING:                 |                  | 1. LOADING:                            |
|    - Warm up VM engine      |                  |    - Extract ctx.SessionID()           |
|      (QuickJS, Starlark)    |                  |    - Sanitize session ID               |
|    - Inject host tools &    |                  |    - Acquire per-session sync.Mutex    |
|      env allowlist          |                  |    - Ensure ./data/workspaces/<id>/    |
|                             |                  |                                        |
| 2. EXECUTION:               |                  | 2. EXECUTION:                          |
|    - In-memory eval(code)   |                  |    - Strict path-jail resolution       |
|    - Host tool call bridge  |                  |    - Atomic write / durable append     |
|    - Memory & CPU limits    |                  |    - Isolated shell (sh -c)            |
|                             |                  |    - Process group kill on timeout     |
| 3. UNLOADING:               |                  |                                        |
|    - Reset() or Close()     |                  | 3. UNLOADING & PERSISTENCE:            |
|    - In-memory state wipes  |                  |    - Flush buffers to disk (Sync)      |
|                             |                  |    - Release per-session Mutex         |
|                             |                  |    - ADK session history -> sqlite-p2p |
|                             |                  |    - Workspace files persist on disk   |
+-----------------------------+                  +----------------------------------------+
```

### 2.1 VM Sandbox Lifecycle (`/pkg/sandbox`)

1. **Loading**:
   - The VM engine (`QuickJSVM`, `StarlarkVM`, `PrologVM`, or `GnoVM`) is initialized during tool creation or on first use via `SandboxManager.GetOrCreateVM(name, cfg)`.
   - A `HostContext` is injected, providing tool proxies for permitted ADK tools and an explicit `env` map.
2. **Execution**:
   - The agent provides code as a string argument (`SandboxRunArgs.Code`).
   - The engine parses and executes the code within the VM's isolated memory space.
   - The code can call back into the host environment through registered host functions (`HostContext.CallTool`).
3. **Unloading**:
   - Execution state is either preserved within the in-memory engine instance for subsequent runs or reset via `SandboxVM.Reset()`.
   - When the host shuts down, `SandboxManager.CloseAll()` cleans up native VM memory. No state is persisted to disk.

### 2.2 Unkernel Workspace Lifecycle (`/pkg/workspace`)

1. **Loading**:
   - On each tool invocation, the tool obtains `ctx.SessionID()`.
   - The session ID is sanitized using `SanitizeSessionID(sessionID)` to prevent directory traversal.
   - A per-session `sync.Mutex` is acquired, serializing file operations within the same session while enabling concurrent execution across different sessions.
   - The persistent workspace directory (`./data/workspaces/<sanitized-session-id>/`) is verified or created with permissions `0o755`.
2. **Execution**:
   - **Path Jailing**: All target paths are checked using `filepath.Clean`, `filepath.Rel`, and ancestor symlink inspection (`filepath.EvalSymlinks`) to guarantee operations stay within the session directory.
   - **Atomic Writes & Bounded Reads**: Writes use temporary files and atomic `os.Rename`; appends use `O_APPEND` with `f.Sync()`; reads are capped at `max_bytes` with truncation flags.
   - **Sandboxed Command Runner (`ExecRunner`)**: Commands execute via `sh -c` inside the workspace root with an isolated environment (`PATH`, `HOME=wsDir`, `TMPDIR=wsDir`). Subprocesses run under an isolated process group (`Setpgid: true`), and timeouts immediately trigger `syscall.SIGKILL` to the entire group.
3. **Unloading & Persistence**:
   - The per-session mutex is released.
   - Files remain durable on host storage under `./data/workspaces/<session-id>/`.
   - The ADK runner records the conversation turn in `sqlite-p2p` (`./data/adk-sessions/sessions.db`). Resuming the same session ID in a subsequent run connects directly to the existing filesystem state.
   - An explicit `reset_workspace` tool (with `confirm: true`) is available if the agent or user wishes to wipe the workspace directory.

---

## 3. Shared Alignment Principles

Despite operating at different layers, both sandbox architectures adhere to the same framework security principles:

1. **No Host Secret Leakage**:
   - Neither sandbox exposes the host's ambient environment variables or credentials.
   - The VM sandbox only receives variables configured under `env:`.
   - The workspace runner sets a minimal, isolated environment (`PATH`, `HOME`, `TMPDIR`).
2. **Execution Deadlines & Resource Bounds**:
   - Both enforce strict timeouts using Go's `context.Context` (typically 5s–30s).
   - Both enforce bounded memory and output buffer limits (stdout/stderr capped at 1 MiB in workspace).
3. **Declarative YAML Configuration**:
   - Both are registered into the unified component registry via `registry.RegisterToolType`.
4. **Pluggable Architecture**:
   - The workspace sandbox defines a pluggable `Runner` interface (`/pkg/workspace/runner.go`).
   - The current `ExecRunner` implementation can be swapped for a WebAssembly/WASI runner (e.g. `wazero`) or an Unkernel WebAssembly Linux guest without modifying the ADK agent tool contracts or directory layout.

---

## 4. Configuration Examples

### 4.1 In-Process VM Sandbox (`type: sandbox`)

```yaml
sandboxes:
  calc_sandbox:
    type: quickjs
    memory_limit_mb: 64
    timeout_ms: 3000
    allow_tools: []

tools:
  eval_js:
    type: sandbox
    sandbox: calc_sandbox
    description: "Evaluate pure JavaScript expressions for mathematical calculations"

agents:
  MathAgent:
    model: gemini-flash
    tools: [eval_js]
```

### 4.2 Persistent Unkernel Workspace Sandbox (`type: workspace`)

```yaml
tools:
  run_shell:
    type: workspace
    op: run_shell
    timeout: 30s
    workspace_root: ./data/workspaces

  write_file:
    type: workspace
    op: write_file
    workspace_root: ./data/workspaces

  read_file:
    type: workspace
    op: read_file
    workspace_root: ./data/workspaces

  list_files:
    type: workspace
    op: list_files
    workspace_root: ./data/workspaces

  reset_workspace:
    type: workspace
    op: reset_workspace
    workspace_root: ./data/workspaces

agents:
  SoftwareEngineerAgent:
    model: gemini-flash
    tools:
      - run_shell
      - write_file
      - read_file
      - list_files
      - reset_workspace
```

---

## 5. Decision Guide: When to Choose Which

```
                            What does the agent need to do?
                                           |
            +------------------------------+------------------------------+
            |                                                             |
    Evaluate a script, DSL,                                    Run shell commands,
    or pure logic in memory                                   manage persistent files,
            |                                                 or compile/build software
            v                                                             v
    [pkg/sandbox]                                                 [pkg/workspace]
    - QuickJS (JavaScript)                                        - run_shell
    - Starlark (Python DSL)                                       - write_file
    - Prolog (Logic engine)                                       - read_file
    - GnoVM (Deterministic Go)                                    - list_files
    - Zero host filesystem footprint                              - Durable ./data/workspaces/
```

- **Choose `pkg/sandbox` (`type: sandbox`)** when:
  - Code generation is strictly computational (e.g., executing a dynamic math formula, evaluating Prolog graph relations, or executing a sandboxed Starlark script).
  - No file storage or persistence across sessions is required.
  - Zero host filesystem footprint and maximum execution density are priorities.

- **Choose `pkg/workspace` (`type: workspace`)** when:
  - The agent acts as an autonomous developer, data scientist, or DevOps assistant.
  - Operations involve multi-step file manipulation (e.g., writing code, compiling, executing unit tests, reading log outputs).
  - Work products and file states must persist across multiple agent turns and across CLI process restarts.
