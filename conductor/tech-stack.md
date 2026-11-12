# Technology Stack

## Core Technologies
- **Language**: Go 1.24+
- **Framework**: ADK-Go (Google Agent Development Kit for Go)
- **Workflow Engine**: ADK 2.0 Graph Workflow Engine supporting cyclic DAGs, payload state mapping, sub-workflows, WASM nodes, and Mermaid visual export (`-export-graph`).
- **Configuration**: YAML (`pkg/config`, `config/config.yaml`)
- **LLM Providers**: Gemini (default: `gemini-2.0-flash`), OpenAI, Ollama, local GGUF
- **Storage/DB**: GORM (PostgreSQL / SQLite) for persistent user/session memory
- **WASM Runtime**: wazero
- **Logic Engine**: Prolog (`ichiban/prolog`)
- **OKF Engine**: `pkg/okf` package implementing deterministic RAG chunking, full-text indexing, and taxonomy management.
- **Editor Protocols**: VS Code Agent Host Protocol (AHP) engine (`pkg/ahp`) implementing JSON-RPC 2.0, dual WebSocket/Stdio transports, client-contributed tool proxying, and streaming over ADK-Go runner.
