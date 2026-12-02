# Product Definition

# Initial Concept
Build tools and agentic workflows for OKF (Open Knowledge Format / Knowledge Catalog) using the `agentic` ADK-Go config-driven multi-agent framework.

## Vision & Overview
The project aims to integrate OKF specification features into `agentic` through specialized deterministic tools and workflow agents:
1. **Deterministic Tools**: Full text indexing, RAG chunking with metadata, taxonomy file access, and file/directory operations.
2. **Workflow Agents**: Query-to-taxonomy extraction via RAG and in-context LLM tagging.

## Core Features & Requirements
- **Deterministic Tools**:
  - Full-text indexing for OKF documents/corpus.
  - RAG chunking parser with metadata retention (tags, taxonomies, sources).
  - Taxonomy retriever tool (`get_taxonomy`).
  - Native filesystem/directory operations for OKF directory structures.
- **Workflow Agents**:
  - `QueryToTaxonomy` workflow agent executing RAG-based taxonomy extraction.
  - In-context LLM agent for identifying applicable taxonomies and tags given a user query and `taxonomy.md`.

## OKF Tools & Agentic Workflows
- Built-in OKF tools: `okf_get_taxonomy`, `okf_file_ops`, `okf_rag_chunker`, `okf_fulltext_index`.
- Workflow agents for user query to taxonomy extraction and RAG tagging.

## VS Code Agent Host Protocol (AHP)
- Microsoft VS Code Agent Host Protocol (AHP) daemon and subprocess support (`pkg/ahp`).
- Decoupled, multi-client session state synchronization across editor windows.
- Bi-directional streaming for model thoughts, text chunk deltas, and turn completion.
- Client-contributed editor tool proxying with timeout management.
- Interactive tool execution approvals with approval/rejection state channels.
- Dual transports: WebSocket/HTTP sublauncher (`-ahp`) and framed Stdio transport (`-ahp-stdio` / `ahp-stdio`).

## HippoRAG Associative Memory & Retrieval
- Neurobiologically-inspired long-term associative memory based on Hippocampal Indexing Theory.
- Unified core engine (`pkg/hipporag`) exposing an ADK Memory Provider (`memory: provider: hipporag`) and an ADK Tool Adapter (`tools: type: hipporag`).
- OpenIE triple extraction (neocortex), dense synonymy embedding linking (parahippocampal), and Personalized PageRank (PPR) spreading activation (hippocampus).
- Decentralized, peer-to-peer replicated graph and document storage backed by `sqlite-p2p` with Hyperswarm topic synchronization.

## Hedge Trading Committee (MCP Edition)
- Multi-agent financial trading committee architecture porting TradingAgents to ADK-Go.
- Hierarchical orchestration: Master Trader delegates across 4 specialist sub-agents (`technical_analyst`, `fundamental_analyst`, `sentiment_analyst`, `risk_manager`).
- Complete offloading of financial data retrieval and quantitative analytics to dedicated Model Context Protocol (MCP) servers (`hedge-mcp`).
- Risk-governed consensus mechanism with risk manager veto power and position sizing enforcement.

## Unkernel Persistent Filesystem Sandbox
- Pure-Go persistent filesystem sandbox adapting Unkernel architecture into ADK-Go (`pkg/workspace`).
- Session-scoped persistent workspace directory per session under `./data/workspaces/<sanitized-session-id>/`.
- Strict path-jail traversal & symlink escape prevention, atomic writes, durable appends, and bounded reads.
- Isolated shell runner with process-group signal termination (`SIGKILL`) on timeout and minimal environment (`PATH`, `HOME`, `TMPDIR`).
- Unified ADK tool type `workspace` exposing operations `run_shell`, `write_file`, `read_file`, `list_files`, and `reset_workspace`.
- CLI runner with `-session <id>`, `-verbose`, and signal handling (`SIGINT`, `SIGTERM`) persisting both conversation state and workspace files across turns and process restarts.




