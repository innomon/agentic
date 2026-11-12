# Implementation Plan: VS Code Agent Host Protocol Support

Implement Microsoft VS Code Agent Host Protocol (AHP) support in `agentic`, enabling decoupled, persistent agent sessions with multi-client synchronization, streaming, tool approvals, client-contributed tools, and dual WebSocket/Stdio transports.

## Phase 1: Protocol Types, JSON-RPC Engine, and State Channels
- [x] Task: Define AHP JSON-RPC 2.0 Protocol Types and Messages (`pkg/ahp/protocol/`)
    - [x] Define protocol schemas for handshake (`initialize`), capabilities negotiation, session creation/attachment, and error codes
    - [x] Define message schemas for user prompts, streaming text chunks, thoughts, and tool call events
    - [x] Implement JSON-RPC 2.0 codec, serialization, deserialization, and request routing
    - [x] Add unit tests for protocol serialization and error handling
- [x] Task: Implement Session State Reducer & Channel Multiplexer (`pkg/ahp/session/`)
    - [x] Implement thread-safe multi-client session state container with immutable state updates
    - [x] Implement channel pub/sub event broadcaster for multi-client synchronization across multiple editor windows
    - [x] Add unit tests for session state transitions, channel subscriptions, and event fan-out
- [x] Task: Conductor - User Manual Verification 'Protocol Types, JSON-RPC Engine, and State Channels' (Protocol in workflow.md)

## Phase 2: ADK Agent Bridge and Tool Proxy Integration
- [x] Task: Build ADK Agent Bridge (`pkg/ahp/bridge/`)
    - [x] Create adapter bridging AHP session events to ADK runner invocations
    - [x] Implement bi-directional streaming: capture model thoughts, text generation deltas, and execution status
    - [x] Implement interactive tool call approval interception and resolution
    - [x] Add unit tests for agent execution lifecycle and approval flows
- [x] Task: Implement Client-Contributed Tools & Server Tool Registry (`pkg/ahp/tools/`)
    - [x] Build dynamic client tool proxy allowing VS Code editor tools (file operations, terminal, diagnostics) to be invoked as ADK tools
    - [x] Implement client tool execution roundtrip over AHP channel with timeouts and error handling
    - [x] Expose server-side tools (OKF, filesystem, sandbox, web search) in AHP capability advertisement
    - [x] Add unit tests for client-contributed tool registration and proxy execution
- [x] Task: Conductor - User Manual Verification 'ADK Agent Bridge and Tool Proxy Integration' (Protocol in workflow.md)

## Phase 3: Transports (WebSocket & Stdio) and Launcher Integration
- [x] Task: Implement WebSocket and HTTP Transport Server (`pkg/ahp/server/`)
    - [x] Implement WebSocket endpoint `/ahp` with JWT authentication and `BYPASS_AUTH` handling
    - [x] Handle client connections, heartbeats, multi-client session attachment, and disconnections
    - [x] Add unit tests for WebSocket handshake, authentication, and message dispatch
- [x] Task: Implement Stdio Transport (`pkg/ahp/stdio/`)
    - [x] Implement framed JSON-RPC over stdin/stdout for direct subprocess spawning by VS Code
    - [x] Add unit tests for stdio framing, reading, and writing
- [x] Task: Integrate Launcher & Command-Line Flags (`pkg/ahp/launcher/` and `main.go`)
    - [x] Create `ahp` web sublauncher in `pkg/ahp/launcher` implementing `web.Sublauncher`
    - [x] Add `-ahp` flag to `main.go` universal/web launcher
    - [x] Add `ahp-stdio` command / CLI flag for running in stdio mode
- [x] Task: Conductor - User Manual Verification 'Transports and Launcher Integration' (Protocol in workflow.md)

## Phase 4: Testing, Example Config, and Documentation
- [x] Task: Unit & End-to-End Integration Tests
    - [x] Write integration test simulating a VS Code client connecting over WebSocket and Stdio, exchanging handshake, running prompt, approving tool, and receiving streaming response
    - [x] Verify complete build with `go build ./...` and `go test ./...`
- [x] Task: Documentation & Example Configuration
    - [x] Create example configuration in `examples/vscode-ahp/config.yaml` with README instructions for VS Code
    - [x] Update `AGENTS.md` and `README.md` with AHP flags, architecture, and protocol usage
- [x] Task: Conductor - User Manual Verification 'Testing, Example Config, and Documentation' (Protocol in workflow.md)
