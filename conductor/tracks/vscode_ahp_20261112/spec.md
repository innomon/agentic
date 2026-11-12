# Specification: VS Code Agent Host Protocol Support

## Overview
Implement support for the Microsoft VS Code Agent Host Protocol (AHP) within the `agentic` ADK-Go multi-agent framework. This enables `agentic` to function as an external, persistent Agent Host daemon or subprocess for VS Code (and compatible editors), supporting long-running decoupled agent sessions, multi-client synchronization, streaming interactions, tool call approvals, and client-contributed tool routing.

## Proposed Architecture
- **Dedicated Package (`pkg/ahp`)**:
  - `protocol`: JSON-RPC 2.0 message definitions, event structures, channel subscription models, capability negotiation, and error types conforming to the Agent Host Protocol specification.
  - `server`: WebSocket and HTTP connection handlers, multiplexer, client connection lifecycle, and heartbeat.
  - `stdio`: Stdio transport runner for direct sub-process spawning by VS Code extension hosts.
  - `session`: Thread-safe session state reducer, multi-client event broadcasting, and state synchronization across multiple editor windows.
  - `bridge`: Bridges AHP sessions to ADK-Go runners/agents, converting ADK streaming events into AHP protocol events and mediating tool approvals.
  - `tools`: Client-contributed tool proxy registry that exposes editor capabilities (file edits, terminal, diagnostics) to ADK agents and routes execution requests back to clients.
- **Launcher Integration (`pkg/ahp/launcher` & `main.go`)**:
  - Add `-ahp` flag to enable the AHP sublauncher on the unified web launcher (default port 8080 or configured port).
  - Add `ahp-stdio` CLI command or `-ahp-stdio` launcher for running agentic directly via standard I/O.
- **Authentication & Security**:
  - Integrate with `pkg/auth` RS256 JWT verifier with support for `BYPASS_AUTH` environment variable during local development.

## Functional Requirements
1. **Transports**:
   - Provide WebSocket & HTTP endpoint (`/ahp` or `/api/ahp`) when `-ahp` is passed to the web launcher.
   - Provide Stdio transport mode for direct pipe communication (`agentic ahp-stdio` or `-stdio`).
2. **Protocol Lifecycle & Capabilities**:
   - Support JSON-RPC 2.0 handshake (`initialize`, capability exchange, protocol versioning).
   - Session lifecycle: create, attach, detach, and terminate sessions.
   - Channel-based pub/sub for session updates, allowing multiple clients to observe and interact with a single agent session.
3. **Agent Execution & Streaming**:
   - Route incoming prompt/message requests to the configured ADK root agent or specified target agent.
   - Stream agent thought processes, incremental message chunks, and status updates back to connected clients in real time.
4. **Tool Management & Approvals**:
   - Expose agent-side tools (including OKF tools, filesystem, sandbox, logic query) in the host tool registry.
   - Support Client-Contributed Tools: Allow VS Code clients to register workspace tools dynamically; ADK agents can invoke these tools with execution routed back to the client.
   - Interactive Tool Call Approvals: Support pausing execution when required and streaming approval requests to connected clients before running sensitive operations.
5. **Session Persistence & Reconnection**:
   - Persist session state through agentic's configured session/memory provider (in-memory or GORM/database).
   - Support seamless reconnect and history hydration when VS Code windows reload or reconnect.

## Non-Functional Requirements
- **Concurrency & Thread Safety**: Safe concurrent read/write across multiple connected clients on the same session.
- **Low Latency**: Streaming responses delivered with minimal buffering over both WebSocket and Stdio.
- **Robust Error Handling**: Standardized JSON-RPC error codes with detailed error diagnostics.
- **Documentation**: Document protocol configuration and VS Code setup in `AGENTS.md` and `README.md`.

## Acceptance Criteria
- [ ] Clean Go implementation in `pkg/ahp` compiling with `go build ./...`.
- [ ] Full unit test coverage for JSON-RPC serialization, session state synchronization, and tool proxy routing.
- [ ] Both WebSocket (`-ahp`) and Stdio transports functional and verified with automated integration tests.
- [ ] Successful end-to-end simulation of agent prompt, streaming tokens, client-contributed tool call roundtrip, and approval flow.
- [ ] Documentation updated in `AGENTS.md` and conductor track records created.

## Out of Scope
- Building or publishing a proprietary VS Code marketplace extension (focus is on the agentic Agent Host protocol server).
- Proprietary Microsoft Copilot backend telemetry or cloud telemetry relay.
