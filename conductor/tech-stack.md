# Technology Stack

## Core Technologies
- **Language**: Go 1.26.10+
- **Framework**: ADK-Go v2.8.0 (Google Agent Development Kit for Go)
- **Workflow Engine**: ADK 2.0 Graph Workflow Engine supporting cyclic DAGs, payload state mapping, sub-workflows, WASM nodes, and Mermaid visual export (`-export-graph`).
- **Configuration**: YAML (`pkg/config`, `config/config.yaml`)
- **LLM Providers**: Gemini (default: `gemini-2.0-flash`), OpenAI, Ollama, local GGUF
- **Storage/DB**: Pure-Go `sqlite-p2p` (`modernc.org/sqlite` + Hyperswarm P2P replication) for persistent and replicated user, session, memory, and GnoVM state
- **WASM Runtime**: wazero
- **Logic Engine**: Prolog (`ichiban/prolog`)
- **OKF Engine**: `pkg/okf` package implementing deterministic RAG chunking, full-text indexing, and taxonomy management.
- **Editor Protocols**: VS Code Agent Host Protocol (AHP) engine (`pkg/ahp`) implementing JSON-RPC 2.0, dual WebSocket/Stdio transports, client-contributed tool proxying, and streaming over ADK-Go runner.
- **Associative Memory & P2P Storage**: HippoRAG engine (`pkg/hipporag`) with Pure-Go Personalized PageRank, dense synonymy embeddings, OpenIE extraction, and `sqlite-p2p` decentralized replication mesh over Hyperswarm DHT.
- **MCP Server Integration**: Remote toolset consumption via Model Context Protocol (`github.com/modelcontextprotocol/go-sdk`) for external quantitative financial tools (`hedge-mcp`).
- **Persistent Filesystem Sandbox**: Pure-Go Unkernel sandbox (`pkg/workspace`) with path-jail resolution, process-group isolated shell execution, atomic file operations, and session persistence across process restarts.
