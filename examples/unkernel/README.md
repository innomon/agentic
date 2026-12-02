# Unkernel Persistent Workspace Agent Example

This example adapts the **Unkernel** persistent filesystem sandbox architecture into the `agentic` ADK-Go framework. It provides an autonomous LLM agent with direct, secure command execution and file management within a session-scoped persistent workspace without requiring any Node.js sidecar or external daemon.

## Features

- **Pure-Go Architecture**: Zero Node.js or cross-process sidecar dependencies.
- **Session-Scoped Persistent Workspaces**: Each session receives a dedicated directory under `./data/workspaces/<sanitized-session-id>/`.
- **Strict Path Jail**: Bounded resolution via `filepath.Rel` and symlink ancestor evaluation (`filepath.EvalSymlinks`) blocks path traversal escapes.
- **Atomic File Operations**: Safe writes using temporary files and atomic renames, durable appends, and bounded reads.
- **Isolated Shell Runner**: Shell commands run via `sh -c` inside the session's workspace with restricted environment variables (`PATH`, `HOME`, `TMPDIR`), bounded outputs (1 MiB cap), and process-group signal termination (`SIGKILL`) on timeout.
- **Cross-Session Durability**: When invoked with `-session <id>`, both the conversation memory (backed by `sqlite-p2p`) and the workspace filesystem state persist across separate CLI invocations and process restarts.

## Tools Provided

The `workspace` tool type registers 5 distinct operations:

| Tool Name | Operation | Description |
|-----------|-----------|-------------|
| `run_shell` | `run_shell` | Execute a command or script in the session workspace directory |
| `write_file` | `write_file` | Create, overwrite, or append to a file inside the workspace |
| `read_file` | `read_file` | Read content from a file (up to `max_bytes` limit) |
| `list_files` | `list_files` | List files and directories (optionally recursive) |
| `reset_workspace` | `reset_workspace` | Wipe workspace files while preserving the session database record |

## Configuration

In `examples/unkernel/config.yaml`:

```yaml
root_agent: persistent_go_fs_agent

models:
  gemini-flash:
    provider: gemini
    model_id: ${GEMINI_MODEL:-gemini-2.5-flash}
    default: true

session:
  provider: sqlite-p2p
  db_path: ./data/adk-sessions/sessions.db
  enable_wal: true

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
  persistent_go_fs_agent:
    description: "Autonomous Pure-Go agent with persistent filesystem sandbox"
    model: gemini-flash
    tools:
      - run_shell
      - write_file
      - read_file
      - list_files
      - reset_workspace
    instruction: |
      You are an expert software engineering assistant operating with a session-scoped persistent filesystem workspace.
      Always treat the session workspace root as your working directory.
```

## Running the Example

### Prerequisites

Set your Gemini API key:
```bash
export GOOGLE_API_KEY="your-gemini-api-key"
```

### Single-Prompt CLI Mode

Execute a multi-tool reasoning turn and persist changes under `./data/workspaces/my-session/`:

```bash
./agentic examples/unkernel/config.yaml \
  -session my-session \
  -verbose \
  -run "Write a python script named fib.py that prints the first 10 fibonacci numbers, execute it with run_shell, and save output to fib.txt."
```

Inspect files created directly on your host:
```bash
ls -la data/workspaces/my-session/
cat data/workspaces/my-session/fib.txt
```

Resume the session in a second call:
```bash
./agentic examples/unkernel/config.yaml \
  -session my-session \
  -verbose \
  -run "Read fib.txt, calculate the sum of those numbers, and write the sum to sum.txt."
```

### Interactive Console Mode

Launch an interactive multi-turn REPL:

```bash
./agentic examples/unkernel/config.yaml console
```

### Automated Smoke Test

Run the end-to-end verification script testing multi-tool execution, cross-session persistence, and session isolation:

```bash
bash examples/unkernel/smoke-test.sh
```
