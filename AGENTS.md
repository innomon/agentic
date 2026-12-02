# Agentic - ADK-Go Framework

## Overview

Agentic is a config-driven agentic framework built on Google's ADK-Go (`google.golang.org/adk/v2 v2.8.0`, Go 1.26.10+). It enables building multi-agent systems entirely through YAML configuration and WebAssembly plugins — no recompilation needed to add new use-cases.

## Commands

```bash
# Build the project
go build -o agentic .

# Run with default config (config/config.yaml)
./agentic console

# Run with custom config (positional config path)
./agentic examples/farmer/config.yaml console

# Run in web UI mode (defaults to api sublauncher)
./agentic web

# Run with flags to enable sublaunchers and set options
./agentic -webui -openclaw -port 8080 -host localhost

# List available Gemini models and their configuration status
go build -o gemini-ls ./cmd/gemini-ls/main.go
./gemini-ls [-v] [-api-key=KEY] [-config=path/to/config.yaml]

# Run tests
go test ./...

# Tidy dependencies
go mod tidy
```

### Command Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-console` | Enable console launcher | `false` |
| `-webui` | Enable Web UI launcher | `false` |
| `-openclaw` | Enable OpenClaw WebSocket gateway | `false` |
| `-ahp` | Enable VS Code Agent Host Protocol launcher | `false` |
| `-ahp-stdio` | Run VS Code Agent Host Protocol over stdio | `false` |
| `-export-graph` | Export workflow graph to Mermaid format and exit | `false` |
| `-a2a` | Enable A2A launcher | `false` |
| `-api` | Enable REST API launcher | `true` |
| `-run` | Run a single message and exit | `""` |
| `-session` | Session ID for execution and workspace persistence | `default-session` |
| `-verbose` | Enable verbose output and tool call traces | `false` |
| `-port` | Port to listen on | `8080` |
| `-host` | Host address for address calculation | `localhost` |

### Console Mode File Attachments

The console supports attaching files using `@/path/to/file` syntax:

```bash
./agentic console
User -> Analyze this document @./document.pdf
User -> Process these files @./image.png @./notes.txt
```

### API File Attachments

Send files via the REST API using base64-encoded inline data:

```bash
# Create session
SESSION=$(curl -s -X POST "http://localhost:8080/api/apps/Agentic/users/user/sessions" \
  -H "Content-Type: application/json" -d '{}' | grep -o '"id":"[^"]*"' | cut -d'"' -f4)

# Send PDF
curl -N -X POST "http://localhost:8080/api/run_sse" \
  -H "Content-Type: application/json" \
  -d '{
    "appName": "Agentic",
    "userId": "user",
    "sessionId": "'"$SESSION"'",
    "streaming": true,
    "newMessage": {
      "role": "user",
      "parts": [
        {"text": "Analyze this document"},
        {"inlineData": {"mimeType": "application/pdf", "data": "'"$(base64 -w0 file.pdf)"'"}}
      ]
    }
  }'
```

## Root Agent

The `root_agent` top-level config field specifies which agent is the entry point. Defaults to `RootAgent` if omitted.

```yaml
root_agent: RootAgent
```

## Project Structure

```
agentic/
├── main.go                      # Entry point (universal launcher)
├── config/
│   └── config.yaml              # Default configuration
├── examples/
│   ├── med-fhir/                # Medical FHIR transcription use-case
│   ├── farmer/                  # Organic farming advisor use-case
│   ├── routing/                 # Role-based routing example
│   ├── search/                  # Web search agent example
│   ├── wasm-sequential/         # WASM orchestrator example
│   ├── prolog-memory/           # Logic-based Prolog knowledge example
│   ├── unkernel/                # Pure-Go persistent filesystem sandbox (Unkernel)
│   └── ml/                      # Local embedded LLM example
├── pkg/
│   ├── ahp/                     # VS Code Agent Host Protocol (AHP) implementation
│   │   ├── protocol/            # JSON-RPC 2.0 schemas & framing codec
│   │   ├── session/             # Multi-client session state & pub/sub broadcaster
│   │   ├── bridge/              # ADK agent invocation & streaming bridge
│   │   ├── tools/               # Client-contributed tool proxy & server catalog
│   │   ├── server/              # WebSocket & HTTP transport handlers
│   │   ├── stdio/               # Subprocess stdio transport runner
│   │   └── launcher/            # Web sublauncher for AHP
│   ├── fsread/                  # Filesystem tool (fs_read)
│   ├── hipporag/                # HippoRAG associative memory & multi-hop retrieval (sqlite-p2p)
│   ├── workspace/               # Session-scoped persistent workspace & sandboxed runner
│   ├── compreg/
│   │   └── compreg.go           # Global component register (shared map)
│   ├── config/
│   │   └── config.go            # Config file loader
│   ├── console/
│   │   └── console.go           # Custom console with @file attachment syntax
│   ├── gnogent/                 # Deterministic GnoVM agent (no LLM)
│   ├── gnovm/                   # GnoVM engine and machine wrappers
│   ├── sandbox/                 # Generic VM sandbox manager
│   ├── auth/
│   │   └── verifier.go          # JWT RS256 token verification
│   ├── memory/
│   │   └── mem2db.go            # sqlite-p2p backed memory service
│   ├── prologmem/               # Prolog logic-based memory
│   ├── routing/                 # Role-based routing agent
│   ├── userdb/
│   │   └── userdb.go            # User profile database (sqlite-p2p)
│   ├── ml/                      # Local embedded LLM (pure Go, GGUF)
│   ├── wasm/                    # WASM extension (wazero runtime)
│   ├── openclaw/
│   │   ├── launcher/
│   │   │   └── launcher.go      # OpenClaw sublauncher
│   └── registry/                # Unified registry (config, components, instances)
├── cmd/
│   ├── clawgate/
│   │   └── main.go              # Standalone OpenClaw gateway binary
│   └── gemini-ls/
│       └── main.go              # Model listing utility
├── go.mod
├── go.sum
├── AGENTS.md                    # This file
└── README.md
```

## Code Conventions

- Use ADK-Go v2 (`google.golang.org/adk/v2`) patterns for agent creation
- Models are created via `google.golang.org/adk/v2/model/gemini`
- Agents use `google.golang.org/adk/v2/agent/llmagent`
- Launcher from `google.golang.org/adk/v2/cmd/launcher`
- Use `universal.NewLauncher()` with custom sub-launchers
- Agent functions should accept `(ctx context.Context, m model.LLM)` and return `(agent.Agent, error)`
- Use `SubAgents` field in `llmagent.Config` for routing to sub-agents
- ADK-Go auto-injects `transfer_to_agent` tool when SubAgents are declared
- **Atomic Transfers**: When an agent performs a task and then transfers to a sub-agent, instruct the agent to call `transfer_to_agent` in the **same response** as its task output.
- **ADK limitation**: Each agent can only have one parent. Duplicate agent trees if multiple parents need the same sub-agent.

## Tools Registry

Tools are defined in YAML and referenced by agents. Register Go handlers for execution:

```yaml
tools:
  my_tool:
    description: Tool description
    parameters:
      param1: {type: string, required: true}

agents:
  MyAgent:
    tools: [my_tool]
```

```go
registry.RegisterToolHandler("my_tool", func(ctx context.Context, args map[string]any) (any, error) {
    return result, nil
})
```

#### Filesystem Tool (`fs_read`)

The `fs_read` built-in tool allows agents to read local files.

```yaml
tools:
  schema_reader:
    type: builtin
    description: Read the FHIR schema
    parameters:
      path: {type: string, required: true}
```

#### Gemini Built-in Tools

Agents using Gemini models can use built-in Google services.

```yaml
tools:
  web_search:
    type: gemini
    tool: google_search
    description: Search the web using Google
```

#### Sandbox Tool

Execute code in isolated VM environments (e.g., GnoVM).

```yaml
tools:
  gno_sandbox:
    type: sandbox
    description: Execute Gno code in a sandbox
    type: gno
    timeout: 5s
    memory_limit_mb: 128
```

#### Workspace Tools (Persistent Filesystem Sandbox)

The `workspace` tool type provides a Pure-Go persistent filesystem sandbox based on Unkernel principles. Each session operates in an isolated directory (`./data/workspaces/<sanitized-session-id>/`) with path-jail guarantees and process-group signal cleanup.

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
```

Operations: `run_shell`, `write_file`, `read_file`, `list_files`, `reset_workspace`. See [`examples/unkernel/`](examples/unkernel/README.md) for full usage.

## UserDB Tools

The `userdb` tool type provides `sqlite-p2p`-backed user profile management.

```yaml
tools:
  get_user_profile:
    type: userdb
    op: get_profile
    db:
      db_path: ./data/users.db
      enable_wal: true
      swarm_topic: "users-swarm"
```

Operations: `get_profile`, `create_user`, `update_status`, `update_roles`, `update_channels`, `delete_user`.

## MCP Toolsets

Agents can connect to external [Model Context Protocol](https://modelcontextprotocol.io/) servers. Supports optional `tool_name_prefix` (ADK v2.8.0+) to namespace exposed tools as `<prefix>_<name>`.

```yaml
agents:
  MyAgent:
    model: gemini-flash
    mcp_toolsets:
      - endpoint: "${MCP_SERVER_URL:-http://localhost:8082}/mcp"
        tool_name_prefix: "ext"
```

## Workflow (DAG) Configuration

The `workflow` agent type executes Directed Acyclic Graphs (DAGs) and cyclic feedback graphs using the ADK 2.0 workflow engine. Workflows consist of nodes (`agent`, `sub_workflow`, `tool`, or `wasm`) and edges that define conditional routing.

```yaml
agents:
  MyWorkflowAgent:
    type: workflow
    description: "Classification and response flow"
    nodes:
      - name: classify
        agent: ClassifierAgent
        retries: 2
      - name: question_handler
        agent: QuestionAgent
      - name: default_handler
        agent: DefaultAgent
    edges:
      - from: START
        to: classify
      - from: classify
        to: question_handler
        route: "question"
      - from: classify
        to: default_handler
        route: "DEFAULT"
```

Nodes can refer to `agent`, `sub_workflow`, `tool`, or `wasm`, and configure per-node `retries` (backed by `workflow.DefaultRetryConfig()`). Per ADK v2.8.0, all node and edge references are validated to reject absolute paths. Edges support the following routing matches:
- `route: "DEFAULT"` (or `default` / empty) - matches the default route when no other conditional route matches.
- `route: "true"` / `route: "false"` - matches boolean routing outputs.
- `route: "123"` - matches integer routing outputs.
- Any other string - matches custom string routes emitted by the source node.

## Custom Agent Types

The component registry uses Go generics for type-safe registration.

```go
registry.RegisterAgentType("myType", func(ctx context.Context, name string, cfg *MyAgentConfig, models registry.ModelRegistry, tools registry.ToolRegistry, sub []agent.Agent) (agent.Agent, error) {
    return myCustomAgent, nil
})
```

Built-in types:
- `llm` (default) - Standard LLM agent
- `sequential`, `parallel`, `loop` - Workflow orchestrators
- `workflow` - DAG-based workflow agent
- `routing` - Role-based routing agent
- `wasm` - WebAssembly agent
- `gnogent` - Deterministic GnoVM agent
- `route_generator` - Dynamic route generator for edge routing in workflows

## Wasm Tools

The `wasm` tool type executes sandboxed WebAssembly modules.

```yaml
tools:
  my_wasm_tool:
    type: wasm
    module_path: ./plugins/tool.wasm
    security:
      allowed_paths: [/data/input]
      allowed_domains: ["*.api.com"]
```

## Logic Query Tool

Exposes an embedded Prolog interpreter as an ADK tool.

```yaml
tools:
  logic_query:
    type: logic_query
    kb_path: ./knowledge.pl
```

Actions: `query`, `assert`, `retract`, `check`, `save`.

## HippoRAG Associative Memory & Retrieval (sqlite-p2p)

HippoRAG models human long-term memory via Hippocampal Indexing Theory: OpenIE triple extraction (neocortex), dense synonymy embedding linking (parahippocampal), and Personalized PageRank spreading activation (hippocampus), backed by decentralized `sqlite-p2p` replication.

### HippoRAG Tool

```yaml
tools:
  hipporag_retriever:
    type: hipporag
    description: "Associative memory and multi-hop knowledge retrieval tool"
    db_path: ./data/hipporag.db
    enable_wal: true
    swarm_topic: "my-swarm-topic"
    synonymy_threshold: 0.80
    damping_factor: 0.85
    top_k: 5
```

Operations: `query` (associative multi-hop search with explanation paths), `index` (document/passage indexing).

### HippoRAG Memory Provider

```yaml
memory:
  provider: hipporag # inmemory, database, gnogent, prolog, hipporag
  db_path: ./data/hipporag.db
  enable_wal: true
  swarm_topic: "my-swarm-topic" # Optional P2P replication across agents
  synonymy_threshold: 0.80
  damping_factor: 0.85
  top_k: 5
```

## Session Configuration

```yaml
session:
  provider: sqlite-p2p # inmemory, sqlite-p2p, database, gnogent, vertexai
  db_path: ./data/sessions.db
  enable_wal: true
  swarm_topic: "sessions-swarm"
```

## Memory Configuration

Memory providers implement both `memory.Service` (`AddSessionToMemory`, `SearchMemory`) and ADK v2.8.0's `memory.EventAdder` (`AddEventsToMemory`) for incremental event ingestion and thought-part exclusion.

```yaml
memory:
  provider: sqlite-p2p # inmemory, sqlite-p2p, database, gnogent, prolog, hipporag
  db_path: ./data/memory.db
  enable_wal: true
  swarm_topic: "memory-swarm"
```

## Auth Configuration

JWT authentication protects API endpoints. Tokens use RS256 signing.

```yaml
auth:
  jwt:
    public_key_path: secrets/jwt_public.pem
    issuer: my-gateway
    audience: agentic
```

## Plugins Configuration

ADK 2.0 plugins are configured at the top level of the YAML config. The framework supports built-in Go plugins (`logging`, `retry_and_reflect`) as well as dynamically loaded WebAssembly (WASM) plugins.

### Built-in Plugins
```yaml
plugins:
  - type: logging
    name: my-logger
  - type: retry_and_reflect
    name: RetryAndReflectPlugin
    max_retries: 3
    error_if_retry_exceeded: false
    scope: invocation # or global
```

### WASM Plugins
WASM plugins run sandboxed WebAssembly binaries that map to the 12 ADK runner lifecycle hooks (e.g. `on_user_message`, `before_run`, `before_tool`, etc.) by exposing corresponding export functions.

```yaml
plugins:
  - type: wasm
    name: my-wasm-plugin
    module_path: ./examples/wasm-plugin/plugin.wasm
    config:
      custom_param: "value"
```

For a full TinyGo WASM plugin implementation, build instructions, and config setup, see the [examples/wasm-plugin](examples/wasm-plugin) directory.



## Environment Variables

- `GOOGLE_API_KEY` - Required for Gemini
- `OPENAI_API_KEY` - Required for OpenAI
- `BYPASS_AUTH` - Set to `true` to skip JWT verification on localhost

## Model Configuration

```yaml
models:
  my-model:
    provider: gemini # gemini, openai, ollama, ml
    model_id: gemini-2.0-flash
    api_key: ${API_KEY}
```

### ML Provider (Local GGUF)

Runs GGUF-quantized models locally in pure Go.

```yaml
models:
  local-llm:
    provider: ml
    model_id: smollm2-135m
    model_path: ./models/SmolLM2-135M-Instruct-Q4_K_M.gguf
    threads: 4
```

Supported architectures: **LLaMA** family and **Granite** family (dense and hybrid).

## OpenClaw Gateway (clawgate)

OpenClaw WebSocket gateway routes client conversations to ADK agents. It can be run as a standalone binary or as a sublauncher within the main `agentic` process.

```bash
# Standalone
go build -o clawgate ./cmd/clawgate/
./clawgate

# Integrated
./agentic -openclaw web
```

## VS Code Agent Host Protocol (AHP)

The Microsoft VS Code Agent Host Protocol (AHP) enables running `agentic` as an external Agent Host daemon or subprocess, supporting bi-directional streaming (text and thoughts), client-contributed editor tools, interactive tool approvals, and multi-client session synchronization.

```bash
# Daemon mode (WebSocket / HTTP at /ahp)
./agentic examples/vscode-ahp/config.yaml -ahp -port 8080

# Subprocess mode over Stdio framing
./agentic examples/vscode-ahp/config.yaml ahp-stdio
# or with CLI flag
./agentic examples/vscode-ahp/config.yaml -ahp-stdio
```

For configuration schemas and editor settings, see the [examples/vscode-ahp](examples/vscode-ahp/README.md) directory.

