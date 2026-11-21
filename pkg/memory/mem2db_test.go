package memory

import (
	"context"
	"testing"
	"time"

	adkmemory "google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

func TestDatabaseMemoryService_AddSessionAndEvents(t *testing.T) {
	ctx := context.Background()
	svc, err := OpenDatabaseMemoryService("sqlite", ":memory:", true)
	if err != nil {
		t.Fatalf("failed to open sqlite memory service: %v", err)
	}

	sessSvc := session.InMemoryService()
	created, err := sessSvc.Create(ctx, &session.CreateRequest{
		AppName:   "test-app",
		UserID:    "user-1",
		SessionID: "sess-1",
	})
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	ev1 := &session.Event{
		ID:        "evt-1",
		Author:    "model",
		Timestamp: time.Now(),
		LLMResponse: model.LLMResponse{
			Content: &genai.Content{
				Role: genai.RoleModel,
				Parts: []*genai.Part{
					{Text: "hidden thought token", Thought: true},
					{Text: "My favorite project is Project Alpha."},
				},
			},
		},
	}
	if err := sessSvc.AppendEvent(ctx, created.Session, ev1); err != nil {
		t.Fatalf("failed to append event: %v", err)
	}

	gotSess, err := sessSvc.Get(ctx, &session.GetRequest{
		AppName:   "test-app",
		UserID:    "user-1",
		SessionID: "sess-1",
	})
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}

	if err := svc.AddSessionToMemory(ctx, gotSess.Session); err != nil {
		t.Fatalf("AddSessionToMemory failed: %v", err)
	}

	// Verify punctuation-tolerant word matching ("Alpha." -> "alpha")
	resp, err := svc.SearchMemory(ctx, &adkmemory.SearchRequest{
		AppName: "test-app",
		UserID:  "user-1",
		Query:   "What is Alpha?",
	})
	if err != nil {
		t.Fatalf("SearchMemory failed: %v", err)
	}
	if len(resp.Memories) != 1 {
		t.Fatalf("expected 1 memory match, got %d", len(resp.Memories))
	}
	if resp.Memories[0].ID != "evt-1" {
		t.Errorf("expected memory ID 'evt-1', got %q", resp.Memories[0].ID)
	}

	// Verify thought part was excluded from searchable words
	thoughtResp, err := svc.SearchMemory(ctx, &adkmemory.SearchRequest{
		AppName: "test-app",
		UserID:  "user-1",
		Query:   "hidden",
	})
	if err != nil {
		t.Fatalf("SearchMemory failed: %v", err)
	}
	if len(thoughtResp.Memories) != 0 {
		t.Errorf("expected 0 matches for thought-only word, got %d", len(thoughtResp.Memories))
	}

	// Test ADK v2.8.0 EventAdder (AddEventsToMemory)
	ev2 := &session.Event{
		ID:        "evt-2",
		Author:    "model",
		Timestamp: time.Now(),
		LLMResponse: model.LLMResponse{
			Content: genai.NewContentFromText("Incremental update for Project Beta!", genai.RoleModel),
		},
	}
	if err := adkmemory.AddEventsToMemory(ctx, svc, &adkmemory.AddEventsRequest{
		AppName:   "test-app",
		UserID:    "user-1",
		SessionID: "sess-1",
		Events:    []*session.Event{ev1, ev2}, // ev1 should be deduplicated
	}); err != nil {
		t.Fatalf("AddEventsToMemory failed: %v", err)
	}

	betaResp, err := svc.SearchMemory(ctx, &adkmemory.SearchRequest{
		AppName: "test-app",
		UserID:  "user-1",
		Query:   "project",
	})
	if err != nil {
		t.Fatalf("SearchMemory failed: %v", err)
	}
	if len(betaResp.Memories) != 2 {
		t.Fatalf("expected 2 deduplicated memories for 'project', got %d", len(betaResp.Memories))
	}
}
