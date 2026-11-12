package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/memory"
	sessionadk "google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool/toolconfirmation"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
)

type functionTool interface {
	Run(ctx agent.Context, args any) (result map[string]any, err error)
}

type dummyToolContext struct {
	context.Context
}

func (c dummyToolContext) Agent() agent.Agent                        { return nil }
func (c dummyToolContext) UserContent() *genai.Content               { return nil }
func (c dummyToolContext) InvocationID() string                      { return "ahp-inv" }
func (c dummyToolContext) AgentName() string                         { return "ahp-agent" }
func (c dummyToolContext) ReadonlyState() sessionadk.ReadonlyState  { return nil }
func (c dummyToolContext) UserID() string                            { return "ahp-user" }
func (c dummyToolContext) AppName() string                           { return "ahp-app" }
func (c dummyToolContext) SessionID() string                         { return "ahp-session" }
func (c dummyToolContext) Branch() string                            { return "root" }
func (c dummyToolContext) IsolationScope() string                    { return "" }
func (c dummyToolContext) Memory() agent.Memory                      { return nil }
func (c dummyToolContext) Session() sessionadk.Session              { return nil }
func (c dummyToolContext) RunConfig() *agent.RunConfig               { return nil }
func (c dummyToolContext) EndInvocation()                            {}
func (c dummyToolContext) Ended() bool                               { return false }
func (c dummyToolContext) ResumedInput(id string) (any, bool)        { return nil, false }
func (c dummyToolContext) OutputForAncestors() []string              { return nil }
func (c dummyToolContext) Path() string                               { return "" }
func (c dummyToolContext) RunID() string                              { return "" }
func (c dummyToolContext) SubScheduler() agent.DynamicSubScheduler    { return nil }
func (c dummyToolContext) WithAgentContext(ctx context.Context) agent.Context { return dummyToolContext{Context: ctx} }
func (c dummyToolContext) WithAgentTimeout(timeout time.Duration) (agent.Context, context.CancelFunc) { return c, func() {} }
func (c dummyToolContext) WithAgentCancel() (agent.Context, context.CancelFunc) { return c, func() {} }
func (c dummyToolContext) WithDelta(d *agent.CommonContextDelta) agent.Context { return c }
func (c dummyToolContext) WithICDelta(d *agent.InvocationContextDelta) agent.InvocationContext { return c }
func (c dummyToolContext) Artifacts() agent.Artifacts                { return nil }
func (c dummyToolContext) State() sessionadk.State                  { return nil }
func (c dummyToolContext) FunctionCallID() string                    { return "ahp-call" }
func (c dummyToolContext) Actions() *sessionadk.EventActions        { return nil }
func (c dummyToolContext) SearchMemory(ctx context.Context, query string) (*memory.SearchResponse, error) {
	return nil, fmt.Errorf("memory search not available")
}
func (c dummyToolContext) RequestConfirmation(hint string, payload any) error {
	return fmt.Errorf("confirmation not supported")
}
func (c dummyToolContext) ToolConfirmation() *toolconfirmation.ToolConfirmation {
	return nil
}
func (c dummyToolContext) WithContext(ctx context.Context) agent.InvocationContext {
	return dummyToolContext{Context: ctx}
}

func TestClientToolProxyExecution(t *testing.T) {
	sess := session.NewSession("sess-proxy-1", "user-1", "Proxy Test", nil)
	clientEvents := make(chan *protocol.Request, 10)
	sess.AttachClient("client-1", clientEvents)

	proxy := NewClientToolProxy(sess, 2*time.Second)

	def := protocol.ToolDefinition{
		Name:             "vscode_readFile",
		Description:      "Reads file from workspace",
		RequiresApproval: false,
	}

	adkTool, err := proxy.BuildTool(def)
	if err != nil {
		t.Fatalf("failed to build tool: %v", err)
	}

	if adkTool.Name() != "vscode_readFile" {
		t.Errorf("expected tool name vscode_readFile, got %s", adkTool.Name())
	}

	ft, ok := adkTool.(functionTool)
	if !ok {
		t.Fatalf("expected tool to implement functionTool")
	}

	// Run tool call in background
	resChan := make(chan any)
	errChan := make(chan error)

	go func() {
		out, err := ft.Run(dummyToolContext{Context: context.Background()}, map[string]any{"path": "main.go"})
		if err != nil {
			errChan <- err
			return
		}
		resChan <- out
	}()

	// Expect client event with tool.call
	var callID string
	for {
		select {
		case req := <-clientEvents:
			if req.Method == "tool.call" {
				var callEvent protocol.EventToolCall
				if err := json.Unmarshal(req.Params, &callEvent); err != nil {
					t.Fatalf("failed to unmarshal EventToolCall: %v", err)
				}
				callID = callEvent.CallID
				break
			}
			// other event like session.status, continue loop
		case <-time.After(1 * time.Second):
			t.Fatalf("timeout waiting for tool.call event")
		}
		if callID != "" {
			break
		}
	}

	// Resolve the client tool call via session
	sess.ResolveClientTool(&protocol.ToolClientResultParams{
		SessionID: "sess-proxy-1",
		CallID:    callID,
		Result:    map[string]any{"content": "package main"},
	})

	select {
	case res := <-resChan:
		m, ok := res.(map[string]any)
		if !ok || m["content"] != "package main" {
			t.Errorf("unexpected tool output: %v", res)
		}
	case err := <-errChan:
		t.Fatalf("tool call returned error: %v", err)
	case <-time.After(1 * time.Second):
		t.Fatalf("timeout waiting for tool result")
	}
}

func TestServerRegistry(t *testing.T) {
	reg := NewServerRegistry()
	sess := session.NewSession("sess-reg", "user-1", "Reg Test", nil)
	proxy := NewClientToolProxy(sess, time.Second)

	t1, err := proxy.BuildTool(protocol.ToolDefinition{
		Name:        "testTool",
		Description: "A test tool",
	})
	if err != nil {
		t.Fatalf("build tool error: %v", err)
	}

	reg.Register(t1, true)

	defs := reg.ListDefinitions()
	if len(defs) != 1 {
		t.Fatalf("expected 1 def, got %d", len(defs))
	}
	if defs[0].Name != "testTool" || !defs[0].RequiresApproval {
		t.Errorf("unexpected def: %+v", defs[0])
	}

	found, ok := reg.GetTool("testTool")
	if !ok || found.Name() != "testTool" {
		t.Errorf("failed to retrieve tool")
	}
}
