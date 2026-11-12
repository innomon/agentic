package ahp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"iter"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/server"
	"github.com/innomon/agentic/pkg/ahp/session"
	"github.com/innomon/agentic/pkg/ahp/stdio"
	"github.com/innomon/agentic/pkg/ahp/tools"
)

// makeMockAgent creates an agent that yields a thought and final text.
func makeMockAgent(t *testing.T) agent.Agent {
	t.Helper()
	a, err := agent.New(agent.Config{
		Name:        "e2e-agent",
		Description: "End-to-End Test Agent",
		Run: func(ctx agent.InvocationContext) iter.Seq2[*adksession.Event, error] {
			return func(yield func(*adksession.Event, error) bool) {
				// 1. Thought delta
				evThought := adksession.NewEvent(ctx, "inv-e2e")
				evThought.Author = "e2e-agent"
				evThought.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: "Pondering the solution...", Thought: true},
					},
				}
				if !yield(evThought, nil) {
					return
				}

				// 2. Final text delta
				evText := adksession.NewEvent(ctx, "inv-e2e")
				evText.Author = "e2e-agent"
				evText.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: "Solution generated successfully for VS Code!"},
					},
				}
				yield(evText, nil)
			}
		},
	})
	if err != nil {
		t.Fatalf("failed to create agent: %v", err)
	}
	return a
}

type dummyToolArgs struct {
	Query string `json:"query"`
}

func setupE2EBridge(t *testing.T, a agent.Agent) (*bridge.AgentBridge, *session.Manager, *tools.ServerRegistry) {
	t.Helper()
	sm := session.NewManager()
	st := tools.NewServerRegistry()

	// Register dummy server tool
	dummyTool, err := functiontool.New(functiontool.Config{
		Name:        "workspace_search",
		Description: "Search workspace files",
	}, func(ctx agent.Context, args dummyToolArgs) (map[string]any, error) {
		return map[string]any{"status": "ok", "matches": []string{"main.go"}}, nil
	})
	if err != nil {
		t.Fatalf("failed to create dummy function tool: %v", err)
	}
	st.Register(dummyTool, false)

	b, err := bridge.New(bridge.Config{
		LauncherConfig: &launcher.Config{
			AgentLoader:    agent.NewSingleLoader(a),
			SessionService: adksession.InMemoryService(),
		},
		SessionManager: sm,
		ServerTools:    st,
	})
	if err != nil {
		t.Fatalf("failed to create agent bridge: %v", err)
	}
	return b, sm, st
}

// TestE2EWebSocket simulates a full VS Code AHP session over WebSocket.
func TestE2EWebSocket(t *testing.T) {
	mockAgent := makeMockAgent(t)
	b, _, _ := setupE2EBridge(t, mockAgent)

	srv := server.New(b, server.Config{
		Path: "/ahp",
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ahp"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.Close()

	// 1. Initialize Handshake
	initReq := protocol.Request{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: mustJSON(t, protocol.InitializeParams{
			ProtocolVersion: "1.0",
			ClientInfo: protocol.ClientInfo{
				Name:    "vscode",
				Version: "1.95.0",
			},
			Capabilities: protocol.ClientCapabilities{
				Streaming:       true,
				ClientTools:     true,
				ToolApprovals:   true,
				MultiClientSync: true,
			},
		}),
	}
	if err := conn.WriteJSON(initReq); err != nil {
		t.Fatalf("failed to write initialize request: %v", err)
	}

	var initResp protocol.Response
	if err := conn.ReadJSON(&initResp); err != nil {
		t.Fatalf("failed to read initialize response: %v", err)
	}
	if initResp.Error != nil {
		t.Fatalf("initialize returned error: %v", initResp.Error)
	}

	resBytes, _ := json.Marshal(initResp.Result)
	var initResult protocol.InitializeResult
	if err := json.Unmarshal(resBytes, &initResult); err != nil {
		t.Fatalf("failed to unmarshal initialize result: %v", err)
	}
	if initResult.HostInfo.Name != "Agentic Agent Host" {
		t.Errorf("expected host name 'Agentic Agent Host', got %q", initResult.HostInfo.Name)
	}
	if len(initResult.Capabilities.ServerTools) == 0 {
		t.Errorf("expected server tools advertised, got 0")
	}

	// 2. Create Session
	createReq := protocol.Request{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "session.create",
		Params: mustJSON(t, protocol.SessionCreateParams{
			SessionID: "sess-vscode-1",
			UserID:    "developer",
			Title:     "VS Code Editing Session",
		}),
	}
	if err := conn.WriteJSON(createReq); err != nil {
		t.Fatalf("failed to write session.create: %v", err)
	}

	var createResp protocol.Response
	if err := conn.ReadJSON(&createResp); err != nil {
		t.Fatalf("failed to read session.create response: %v", err)
	}
	if createResp.Error != nil {
		t.Fatalf("session.create error: %v", createResp.Error)
	}

	// 3. Send Prompt
	promptReq := protocol.Request{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "session.send",
		Params: mustJSON(t, protocol.SessionSendParams{
			SessionID: "sess-vscode-1",
			UserID:    "developer",
			Text:      "Refactor main.go",
			ClientTools: []protocol.ToolDefinition{
				{
					Name:        "editor_openFile",
					Description: "Open file in editor",
					Parameters:  json.RawMessage(`{"type":"object"}`),
				},
			},
		}),
	}
	if err := conn.WriteJSON(promptReq); err != nil {
		t.Fatalf("failed to write session.send: %v", err)
	}

	// 4. Collect streaming events and prompt response
	var gotThought, gotChunk, gotTurnComplete bool
	timeout := time.After(3 * time.Second)

	for {
		select {
		case <-timeout:
			t.Fatalf("timed out waiting for streaming events (thought=%v, chunk=%v, complete=%v)",
				gotThought, gotChunk, gotTurnComplete)
		default:
		}

		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		var raw map[string]any
		if err := conn.ReadJSON(&raw); err != nil {
			if strings.Contains(err.Error(), "timeout") {
				continue
			}
			t.Fatalf("read message error: %v", err)
		}

		// Check if it's an agent chunk notification
		if method, ok := raw["method"].(string); ok && method == "agent.chunk" {
			paramsBytes, _ := json.Marshal(raw["params"])
			var chunk protocol.EventStreamChunk
			_ = json.Unmarshal(paramsBytes, &chunk)

			if chunk.Kind == "thought" {
				gotThought = true
			} else if chunk.Kind == "text" {
				gotChunk = true
			}
			if chunk.IsFinal {
				gotTurnComplete = true
			}
		}

		// Check if it's prompt response
		if id, ok := raw["id"].(float64); ok && int(id) == 3 {
			if raw["error"] != nil {
				t.Fatalf("prompt returned error: %v", raw["error"])
			}
		}

		if gotThought && gotChunk && gotTurnComplete {
			break
		}
	}

	if !gotThought {
		t.Errorf("expected model thought event")
	}
	if !gotChunk {
		t.Errorf("expected text chunk event")
	}
	if !gotTurnComplete {
		t.Errorf("expected turn complete event")
	}
}

// TestE2EStdio simulates a full VS Code AHP session running over Stdio framing.
func TestE2EStdio(t *testing.T) {
	mockAgent := makeMockAgent(t)
	b, _, _ := setupE2EBridge(t, mockAgent)

	var inBuf, outBuf bytes.Buffer

	// Prepare client input frames
	writer := protocol.NewStdioWriter(&inBuf)

	// 1. Initialize
	initReq := &protocol.Request{
		JSONRPC: "2.0",
		ID:      10,
		Method:  "initialize",
		Params: mustJSON(t, protocol.InitializeParams{
			ProtocolVersion: "1.0",
			ClientInfo: protocol.ClientInfo{
				Name:    "vscode-subprocess",
				Version: "1.95.0",
			},
		}),
	}
	if err := writer.WriteFrame(initReq); err != nil {
		t.Fatalf("write init request: %v", err)
	}

	// 2. Create session
	createReq := &protocol.Request{
		JSONRPC: "2.0",
		ID:      11,
		Method:  "session.create",
		Params: mustJSON(t, protocol.SessionCreateParams{
			SessionID: "sess-stdio-1",
			UserID:    "dev",
			Title:     "Stdio Session",
		}),
	}
	if err := writer.WriteFrame(createReq); err != nil {
		t.Fatalf("write create request: %v", err)
	}

	// 3. Prompt
	promptReq := &protocol.Request{
		JSONRPC: "2.0",
		ID:      12,
		Method:  "session.send",
		Params: mustJSON(t, protocol.SessionSendParams{
			SessionID: "sess-stdio-1",
			UserID:    "dev",
			Text:      "Hello via Stdio",
		}),
	}
	if err := writer.WriteFrame(promptReq); err != nil {
		t.Fatalf("write prompt request: %v", err)
	}

	// Run stdio runner
	runner := stdio.NewRunner(b, &inBuf, &outBuf)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil && err != context.DeadlineExceeded {
		t.Fatalf("stdio runner error: %v", err)
	}

	// Read and parse output frames from outBuf
	reader := protocol.NewStdioReader(&outBuf)
	var gotInitResp, gotCreateResp, gotPromptResp bool

	for {
		data, err := reader.ReadRaw()
		if err != nil {
			break
		}
		var rpc map[string]any
		if err := json.Unmarshal(data, &rpc); err != nil {
			continue
		}
		if id, ok := rpc["id"].(float64); ok {
			switch int(id) {
			case 10:
				gotInitResp = true
			case 11:
				gotCreateResp = true
			case 12:
				gotPromptResp = true
			}
		}
	}

	if !gotInitResp {
		t.Errorf("expected initialize response in stdio output")
	}
	if !gotCreateResp {
		t.Errorf("expected session.create response in stdio output")
	}
	if !gotPromptResp {
		t.Errorf("expected session.send response in stdio output")
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	return json.RawMessage(b)
}
