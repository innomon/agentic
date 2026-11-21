package storage

import (
	"context"
	"testing"
	"time"

	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

func TestGnogentSessionAndMemoryServices_SQLiteP2P(t *testing.T) {
	ctx := context.Background()

	sessSvc, err := OpenGnogentSessionService(Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatalf("OpenGnogentSessionService failed: %v", err)
	}
	defer sessSvc.Close()

	memSvc, err := OpenGnogentMemoryService(Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatalf("OpenGnogentMemoryService failed: %v", err)
	}
	defer memSvc.Close()

	created, err := sessSvc.Create(ctx, &session.CreateRequest{
		AppName:   "app1",
		UserID:    "u1",
		SessionID: "s1",
		State:     map[string]any{"key": "val"},
	})
	if err != nil {
		t.Fatalf("Create session failed: %v", err)
	}

	ev := &session.Event{
		ID:        "e1",
		Author:    "model",
		Timestamp: time.Now(),
		LLMResponse: model.LLMResponse{
			Content: genai.NewContentFromText("Hello decentralized world!", genai.RoleModel),
		},
	}
	if err := sessSvc.AppendEvent(ctx, created.Session, ev); err != nil {
		t.Fatalf("AppendEvent failed: %v", err)
	}

	got, err := sessSvc.Get(ctx, &session.GetRequest{
		AppName:   "app1",
		UserID:    "u1",
		SessionID: "s1",
	})
	if err != nil {
		t.Fatalf("Get session failed: %v", err)
	}
	if got.Session.Events().Len() != 1 {
		t.Fatalf("expected 1 event, got %d", got.Session.Events().Len())
	}

	if err := memSvc.AddSessionToMemory(ctx, got.Session); err != nil {
		t.Fatalf("AddSessionToMemory failed: %v", err)
	}

	searchRes, err := memSvc.SearchMemory(ctx, &memory.SearchRequest{
		AppName: "app1",
		UserID:  "u1",
		Query:   "decentralized?",
	})
	if err != nil {
		t.Fatalf("SearchMemory failed: %v", err)
	}
	if len(searchRes.Memories) != 1 {
		t.Fatalf("expected 1 memory result, got %d", len(searchRes.Memories))
	}
}
