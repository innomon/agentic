package session

import (
	"testing"
	"time"

	"github.com/innomon/agentic/pkg/ahp/protocol"
)

func TestSessionLifecycleAndBroadcast(t *testing.T) {
	mgr := NewManager()

	sess, err := mgr.CreateSession("test-sess-1", "user-1", "Test Title", map[string]string{"env": "test"})
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	if sess.ID() != "test-sess-1" {
		t.Errorf("expected session ID test-sess-1, got %s", sess.ID())
	}
	if sess.Status() != "idle" {
		t.Errorf("expected initial status idle, got %s", sess.Status())
	}

	// Attach two clients
	client1Ch := make(chan *protocol.Request, 10)
	client2Ch := make(chan *protocol.Request, 10)

	sess.AttachClient("client-1", client1Ch)
	sess.AttachClient("client-2", client2Ch)

	if sess.ClientCount() != 2 {
		t.Errorf("expected 2 clients, got %d", sess.ClientCount())
	}

	// Update status -> should broadcast
	sess.SetStatus("busy")
	if sess.Status() != "busy" {
		t.Errorf("expected status busy, got %s", sess.Status())
	}

	select {
	case req := <-client1Ch:
		if req.Method != "session.status" {
			t.Errorf("expected session.status, got %s", req.Method)
		}
	case <-time.After(100 * time.Millisecond):
		t.Errorf("client 1 did not receive status broadcast")
	}

	select {
	case req := <-client2Ch:
		if req.Method != "session.status" {
			t.Errorf("expected session.status, got %s", req.Method)
		}
	case <-time.After(100 * time.Millisecond):
		t.Errorf("client 2 did not receive status broadcast")
	}

	// Add turn & append delta
	sess.AddTurn(protocol.MessageTurn{
		TurnID: "turn-1",
		Role:   "assistant",
		Text:   "",
		Status: "streaming",
	})

	sess.AppendDelta("turn-1", "text", "Hello ")
	sess.AppendDelta("turn-1", "text", "World!")

	snap := sess.Snapshot()
	if len(snap.Turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(snap.Turns))
	}
	if snap.Turns[0].Text != "Hello World!" {
		t.Errorf("expected 'Hello World!', got %q", snap.Turns[0].Text)
	}

	// Test pending approvals
	pa := sess.RegisterPendingApproval("call-123", "bash", []byte(`{"cmd":"ls"}`), false)
	go func() {
		time.Sleep(10 * time.Millisecond)
		sess.ResolveApproval("call-123", true, "user approved")
	}()

	select {
	case approved := <-pa.ResponseCh:
		if !approved {
			t.Errorf("expected approved true")
		}
	case <-time.After(500 * time.Millisecond):
		t.Errorf("timed out waiting for approval")
	}

	// Test client tool resolution
	resCh := sess.RegisterPendingClientTool("tool-call-1")
	go func() {
		time.Sleep(10 * time.Millisecond)
		sess.ResolveClientTool(&protocol.ToolClientResultParams{
			SessionID: "test-sess-1",
			CallID:    "tool-call-1",
			Result:    "file content",
		})
	}()

	select {
	case res := <-resCh:
		if res.Result != "file content" {
			t.Errorf("expected 'file content', got %v", res.Result)
		}
	case <-time.After(500 * time.Millisecond):
		t.Errorf("timed out waiting for client tool result")
	}

	// Detach client
	sess.DetachClient("client-1")
	if sess.ClientCount() != 1 {
		t.Errorf("expected 1 client after detach, got %d", sess.ClientCount())
	}

	// List sessions
	summaries := mgr.ListSessions()
	if len(summaries) != 1 {
		t.Errorf("expected 1 summary, got %d", len(summaries))
	}

	// Delete session
	if err := mgr.DeleteSession("test-sess-1"); err != nil {
		t.Errorf("delete session error: %v", err)
	}
}
