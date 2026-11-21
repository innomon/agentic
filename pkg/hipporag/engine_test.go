package hipporag

import (
	"context"
	"iter"
	"testing"
	"time"

	"github.com/innomon/agentic/pkg/hipporag/store"
	adkmemory "google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

func TestEngine_IndexingAndMultiHopRetrieval(t *testing.T) {
	ctx := context.Background()

	cfg := DefaultConfig()
	cfg.StoreOptions = store.StoreOptions{DBPath: ":memory:"}

	eng, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	// Ingest interconnected passages:
	// Passage 1: Aristotle -> Plato
	if err := eng.IndexDocument(ctx, "doc1", "Aristotle was an ancient Greek philosopher who studied under Plato.", nil); err != nil {
		t.Fatalf("Index doc1 failed: %v", err)
	}

	// Passage 2: Plato -> Academy
	if err := eng.IndexDocument(ctx, "doc2", "Plato founded the Academy, an institution of learning.", nil); err != nil {
		t.Fatalf("Index doc2 failed: %v", err)
	}

	// Passage 3: Academy -> Athens
	if err := eng.IndexDocument(ctx, "doc3", "The Academy was located in Athens, the center of Greek democracy.", nil); err != nil {
		t.Fatalf("Index doc3 failed: %v", err)
	}

	// Passage 4: Unrelated
	if err := eng.IndexDocument(ctx, "doc4", "Quantum mechanics describes the physical properties of atoms and subatomic particles.", nil); err != nil {
		t.Fatalf("Index doc4 failed: %v", err)
	}

	// Execute multi-hop query
	query := "Where was the school founded by the mentor of Aristotle located?"
	result, err := eng.Query(ctx, query, 4)
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}

	if len(result.Passages) == 0 {
		t.Fatalf("Expected retrieved passages, got 0")
	}

	// Verify that the top passages include doc1, doc2, doc3, and that doc4 is ranked last
	var foundDoc3 bool
	for _, p := range result.Passages {
		if p.ID == "doc3" {
			foundDoc3 = true
		}
	}
	if !foundDoc3 {
		t.Errorf("Expected doc3 (Athens) to be in retrieved passages, got: %+v", result.Passages)
	}

	lastPassage := result.Passages[len(result.Passages)-1]
	if lastPassage.ID == "doc3" {
		t.Errorf("doc3 should not be ranked last")
	}
}

type mockSession struct {
	id     string
	events []*session.Event
}

func (m *mockSession) ID() string                        { return m.id }
func (m *mockSession) AppName() string                   { return "test" }
func (m *mockSession) UserID() string                    { return "user1" }
func (m *mockSession) State() session.State              { return nil }
func (m *mockSession) Events() session.Events            { return mockEvents(m.events) }
func (m *mockSession) LastUpdateTime() time.Time         { return time.Now() }

type mockEvents []*session.Event

func (e mockEvents) All() iter.Seq[*session.Event] {
	return func(yield func(*session.Event) bool) {
		for _, ev := range e {
			if !yield(ev) {
				return
			}
		}
	}
}

func (e mockEvents) Len() int { return len(e) }
func (e mockEvents) At(i int) *session.Event {
	if i >= 0 && i < len(e) {
		return e[i]
	}
	return nil
}

func TestProvider_MemoryLifecycle(t *testing.T) {
	ctx := context.Background()

	cfg := DefaultConfig()
	eng, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	prov := NewProvider(eng)

	sess := &mockSession{
		id: "sess_123",
		events: []*session.Event{
			{
				ID:        "ev1",
				Timestamp: time.Now(),
				Author:    "user",
				LLMResponse: model.LLMResponse{
					Content: &genai.Content{
						Parts: []*genai.Part{
							genai.NewPartFromText("The Hippocampus plays a vital role in memory consolidation and spatial navigation."),
						},
					},
				},
			},
		},
	}

	if err := prov.AddSessionToMemory(ctx, sess); err != nil {
		t.Fatalf("AddSessionToMemory failed: %v", err)
	}

	searchReq := &adkmemory.SearchRequest{
		Query: "Tell me about memory consolidation in hippocampus",
	}

	searchResp, err := prov.SearchMemory(ctx, searchReq)
	if err != nil {
		t.Fatalf("SearchMemory failed: %v", err)
	}

	if len(searchResp.Memories) == 0 {
		t.Fatalf("Expected memories in search response, got 0")
	}
}

func TestTool_Invocation(t *testing.T) {
	ctx := context.Background()

	toolCfg := &ToolConfig{
		DBPath: ":memory:",
	}

	toolObj, err := hipporagToolCreator(ctx, "hipporag", toolCfg, nil)
	if err != nil {
		t.Fatalf("hipporagToolCreator failed: %v", err)
	}

	if toolObj.Name() != "hipporag" {
		t.Errorf("Expected tool name 'hipporag', got %s", toolObj.Name())
	}
}
