# VS Code Agent Host Protocol (AHP) Example

This example demonstrates how to run `agentic` as an external Agent Host for Microsoft Visual Studio Code and compatible editor environments using the **VS Code Agent Host Protocol (AHP)**.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    VS Code Editor Windows                   │
│   (Window 1: Chat UI)                (Window 2: Terminal)   │
└──────────────┬───────────────────────────────┬──────────────┘
               │                               │
        WebSocket / HTTP                WebSocket / HTTP
         (/ahp endpoint)                 (/ahp endpoint)
               │                               │
               ▼                               ▼
┌─────────────────────────────────────────────────────────────┐
│                       Agentic AHP Host                      │
│                                                             │
│   ┌─────────────────────────────────────────────────────┐   │
│   │   JSON-RPC 2.0 Engine & Multi-Client Session Mgr    │   │
│   │   (State Synchronization, Event Broadcaster)        │   │
│   └──────────────────────────┬──────────────────────────┘   │
│                              │                              │
│   ┌──────────────────────────▼──────────────────────────┐   │
│   │                   AHP Agent Bridge                  │   │
│   │   - Streaming text deltas & model thoughts          │   │
│   │   - Interactive tool approval interception          │   │
│   │   - Client-contributed tool proxy (editor tools)    │   │
│   └──────────────────────────┬──────────────────────────┘   │
│                              │                              │
│                              ▼                              │
│                      ADK-Go Agent Runner                    │
└─────────────────────────────────────────────────────────────┘
```

## Running the AHP Host

### 1. Daemon Mode (WebSocket / HTTP)

Start `agentic` as a persistent background daemon or service:

```bash
./agentic examples/vscode-ahp/config.yaml -ahp -port 8080
```

By default, the AHP gateway is available at:
- **WebSocket / HTTP Endpoint:** `ws://localhost:8080/ahp` and `http://localhost:8080/ahp`
- If JWT authentication is configured, tokens are verified using RS256. For local development, set `BYPASS_AUTH=true`.

### 2. Subprocess Mode (Stdio Transport)

To run `agentic` as a direct subprocess spawned by VS Code using standard input/output framing:

```bash
./agentic examples/vscode-ahp/config.yaml ahp-stdio
```
or:
```bash
./agentic examples/vscode-ahp/config.yaml -ahp-stdio
```

## VS Code Client Configuration

In your VS Code `settings.json` or extension host manifest:

```json
{
  "agentHost.protocol": "ahp",
  "agentHost.transport": "websocket",
  "agentHost.endpoint": "ws://localhost:8080/ahp",
  "agentHost.reconnect": true,
  "agentHost.capabilities": {
    "streaming": true,
    "toolApprovals": true,
    "clientTools": true,
    "multiClientSync": true
  }
}
```

Or for Stdio transport:

```json
{
  "agentHost.protocol": "ahp",
  "agentHost.transport": "stdio",
  "agentHost.command": "/path/to/agentic",
  "agentHost.args": ["/path/to/examples/vscode-ahp/config.yaml", "ahp-stdio"]
}
```

## Protocol RPC Reference

| Method | Type | Description |
|--------|------|-------------|
| `initialize` | Request | Negotiates protocol version, host capabilities, and server tool catalog |
| `initialized` | Notification | Client notification confirming handshake completion |
| `session.create` | Request | Creates an isolated session with optional client-contributed tools |
| `session.attach` | Request | Attaches an additional editor window to an existing session |
| `session.detach` | Request | Detaches an editor client from a session |
| `session.list` | Request | Lists active and persisted sessions |
| `session.delete` | Request | Deletes a session |
| `session.send` | Request | Submits user prompt with optional file attachments and client tools |
| `tool.approve` | Request | Submits human approval/rejection decision for a gated tool call |
| `tool.clientResult`| Request | Returns execution result from a client-contributed tool |
| `agent.chunk` | Notification | Streamed text delta, model thought, or turn completion signal |
| `agent.error` | Notification | Execution error notification |
