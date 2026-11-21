# ADK-Go v2.8.0 Upgrade Guide

## Overview
`agentic` has been upgraded from `google.golang.org/adk/v2 v2.3.0` to [`v2.8.0`](https://github.com/google/adk-go/releases/tag/v2.8.0).

## Key Changes & Requirements

### 1. Go Toolchain Requirement (`Go 1.26.10+`)
- `google.golang.org/adk/v2 v2.8.0` requires Go `>= 1.26.10`.
- Companion dependencies updated alongside the upgrade include `google.golang.org/genai v1.77.0`, `github.com/modelcontextprotocol/go-sdk v1.8.0`, `github.com/a2aproject/a2a-go/v2 v2.7.0`, and `github.com/openai/openai-go/v3 v3.91.1`.

### 2. Relative Path Policy in Workflows (Breaking Change in ADK v2.8.0)
- ADK v2.8.0 disallows absolute `config_path` references in workflow edge and agent definitions, as well as symlink-materialized config directories.
- `WorkflowAgentConfig.Validate()` in `pkg/registry/agents.go` enforces that all node (`name`, `agent`, `sub_workflow`, `tool`, `wasm`, `fallback_node`) and edge (`from`, `to`) references use relative identifiers.

### 3. Incremental Memory Ingestion (`memory.EventAdder`)
- ADK v2.8.0 introduces `memory.EventAdder` (`AddEventsToMemory(ctx, *memory.AddEventsRequest)`) to support appending event deltas without re-ingesting an entire session, and aligns keyword extraction with `adk-python` (`\w+` Unicode word boundaries while excluding `Thought` parts).
- `DatabaseMemoryService` (`pkg/memory/mem2db.go`), `hipporag.Provider` (`pkg/hipporag/provider.go`), and `prologmem.Service` (`pkg/prologmem/service.go`) now implement `memory.EventAdder`, filter out internal `Thought` parts from memory indexing, and preserve event IDs on `memory.Entry`.

### 4. Workflow Node Retry Configuration & MCP Tool Prefixes
- **Workflow Node Retries**: `retries` on workflow nodes (`pkg/registry/agents.go`) is wired into `workflow.NodeConfig.RetryConfig` via `workflow.DefaultRetryConfig()`.
- **MCP Toolset Prefixes**: `mcp_toolsets` entries in `pkg/registry/agents.go` now support `tool_name_prefix` (`mcptoolset.Config.ToolNamePrefix`), exposing remote MCP tools as `<prefix>_<name>`.
