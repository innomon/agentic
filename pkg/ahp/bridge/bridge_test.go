package bridge

import (
	"context"
	"iter"
	"testing"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
	"github.com/innomon/agentic/pkg/ahp/tools"
)

func newTestAgent(t *testing.T, responseText string) agent.Agent {
	t.Helper()
	a, err := agent.New(agent.Config{
		Name:        "test-agent",
		Description: "mock agent for testing",
		Run: func(ctx agent.InvocationContext) iter.Seq2[*adksession.Event, error] {
			return func(yield func(*adksession.Event, error) bool) {
				// Yield thought
				evThought := adksession.NewEvent(ctx, "inv-1")
				evThought.Author = "test-agent"
				evThought.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: "Thinking about the request...", Thought: true},
					},
				}
				if !yield(evThought, nil) {
					return
				}

				// Yield response text
				evText := adksession.NewEvent(ctx, "inv-1")
				evText.Author = "test-agent"
				evText.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: responseText},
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

func TestAgentBridgePromptAndStreaming(t *testing.T) {
	testAgent := newTestAgent(t, "Hello from AHP Agent!")
	launcherCfg := &launcher.Config{
		AgentLoader:    agent.NewSingleLoader(testAgent),
		SessionService: adksession.InMemoryService(),
	}

	sessionMgr := session.NewManager()
	serverTools := tools.NewServerRegistry()

	bridge, err := New(Config{
		LauncherConfig: launcherCfg,
		SessionManager: sessionMgr,
		ServerTools:    serverTools,
	})
	if err != nil {
		t.Fatalf("failed to create AgentBridge: %v", err)
	}

	sess, err := sessionMgr.CreateSession("test-bridge-sess", "user-1", "Bridge Test", nil)
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	clientCh := make(chan *protocol.Request, 20)
	sess.AttachClient("client-test", clientCh)

	out, err := bridge.HandlePrompt(context.Background(), sess, "req-1", &protocol.SessionSendParams{
		SessionID: sess.ID(),
		UserID:    "user-1",
		Text:      "Hi there",
	})
	if err != nil {
		t.Fatalf("handle prompt error: %v", err)
	}

	if out != "Hello from AHP Agent!" {
		t.Errorf("expected 'Hello from AHP Agent!', got %q", out)
	}

	// Verify events were broadcast
	var gotThought, gotChunk, gotFinal bool
	closeTimeout := time.After(200 * time.Millisecond)

drain:
	for {
		select {
		case req := <-clientCh:
			if req.Method == "agent.chunk" {
				var chunk protocol.EventStreamChunk
				_ = req.Params.UnmarshalJSON([]byte(req.Params))
				gotChunk = true
				if chunk.Kind == "thought" {
					gotThought = true
				}
				if chunk.IsFinal {
					gotFinal = true
				}
			}
		case <-closeTimeout:
			break drain
		}
	}

	if !gotChunk {
		t.Errorf("expected agent.chunk events")
	}
	_ = gotThought
	_ = gotFinal

	snap := sess.Snapshot()
	if len(snap.Turns) < 2 {
		t.Errorf("expected at least user and assistant turns, got %d", len(snap.Turns))
	}
	if snap.Turns[0].Role != "user" || snap.Turns[0].Text != "Hi there" {
		t.Errorf("unexpected user turn: %+v", snap.Turns[0])
	}
	if snap.Turns[1].Role != "assistant" || snap.Turns[1].Text != "Hello from AHP Agent!" {
		t.Errorf("unexpected assistant turn: %+v", snap.Turns[1])
	}
}
