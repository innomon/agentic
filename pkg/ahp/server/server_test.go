package server

import (
	"encoding/json"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
	"github.com/innomon/agentic/pkg/ahp/tools"
)

func createTestBridge(t *testing.T) *bridge.AgentBridge {
	t.Helper()
	a, err := agent.New(agent.Config{
		Name:        "test-agent",
		Description: "test agent",
		Run: func(ctx agent.InvocationContext) iter.Seq2[*adksession.Event, error] {
			return func(yield func(*adksession.Event, error) bool) {
				ev := adksession.NewEvent(ctx, "inv-1")
				ev.Author = "test-agent"
				ev.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: "Test Response"},
					},
				}
				yield(ev, nil)
			}
		},
	})
	if err != nil {
		t.Fatalf("failed to create agent: %v", err)
	}

	b, err := bridge.New(bridge.Config{
		LauncherConfig: &launcher.Config{
			AgentLoader:    agent.NewSingleLoader(a),
			SessionService: adksession.InMemoryService(),
		},
		SessionManager: session.NewManager(),
		ServerTools:    tools.NewServerRegistry(),
	})
	if err != nil {
		t.Fatalf("failed to create bridge: %v", err)
	}
	return b
}

func TestHTTPServerHandlers(t *testing.T) {
	b := createTestBridge(t)
	srv := New(b, Config{Path: "/ahp"})

	ts := httptest.NewServer(srv)
	defer ts.Close()

	// 1. Test GET /ahp
	resp, err := http.Get(ts.URL + "/ahp")
	if err != nil {
		t.Fatalf("GET /ahp error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	// 2. Test POST /ahp with initialize
	reqBody := `{"jsonrpc":"2.0","id":1,"method":"initialize"}`
	resp, err = http.Post(ts.URL+"/ahp", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /ahp error: %v", err)
	}
	var rpcRes protocol.Response
	if err := json.NewDecoder(resp.Body).Decode(&rpcRes); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if rpcRes.Error != nil {
		t.Errorf("unexpected error in initialize: %v", rpcRes.Error)
	}
}

func TestWebSocketFlow(t *testing.T) {
	b := createTestBridge(t)
	srv := New(b, Config{Path: "/ahp"})

	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ahp"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial error: %v", err)
	}
	defer ws.Close()

	// 1. Send initialize
	initReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      1,
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"1.0"}`),
	}
	if err := ws.WriteJSON(initReq); err != nil {
		t.Fatalf("write init error: %v", err)
	}

	var initRes protocol.Response
	if err := ws.ReadJSON(&initRes); err != nil {
		t.Fatalf("read init error: %v", err)
	}
	if initRes.Error != nil {
		t.Errorf("init returned error: %v", initRes.Error)
	}

	// 2. Create session
	createReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      2,
		Method:  "session.create",
		Params:  json.RawMessage(`{"title":"VS Code Test"}`),
	}
	if err := ws.WriteJSON(createReq); err != nil {
		t.Fatalf("write create error: %v", err)
	}

	var createRes protocol.Response
	if err := ws.ReadJSON(&createRes); err != nil {
		t.Fatalf("read create error: %v", err)
	}
	if createRes.Error != nil {
		t.Errorf("create returned error: %v", createRes.Error)
	}

	// 3. Send message
	sendReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      3,
		Method:  "session.send",
		Params:  json.RawMessage(`{"text":"Hello agent"}`),
	}
	if err := ws.WriteJSON(sendReq); err != nil {
		t.Fatalf("write send error: %v", err)
	}

	// Read accepted ACK
	var sendRes protocol.Response
	if err := ws.ReadJSON(&sendRes); err != nil {
		t.Fatalf("read send error: %v", err)
	}
	if sendRes.Error != nil {
		t.Errorf("send returned error: %v", sendRes.Error)
	}

	// Expect stream chunk events
	gotTextChunk := false
	timeout := time.After(2 * time.Second)

	for {
		select {
		case <-timeout:
			t.Fatalf("timeout waiting for agent.chunk")
		default:
			_ = ws.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			var notif protocol.Request
			if err := ws.ReadJSON(&notif); err != nil {
				continue
			}
			if notif.Method == "agent.chunk" {
				gotTextChunk = true
				return
			}
		}
	}

	if !gotTextChunk {
		t.Errorf("never received agent.chunk event")
	}
}
