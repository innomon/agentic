package hipporag

import (
	"context"
	"fmt"
	"strings"

	"github.com/innomon/agentic/pkg/hipporag/store"
	"github.com/innomon/agentic/pkg/registry"
	adkmemory "google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

var (
	_ adkmemory.Service    = (*Provider)(nil)
	_ adkmemory.EventAdder = (*Provider)(nil)
)

// Provider implements the ADK adkmemory.Service interface using HippoRAG.
type Provider struct {
	engine *Engine
}

// NewProvider creates a new ADK memory service backed by HippoRAG.
func NewProvider(engine *Engine) *Provider {
	return &Provider{engine: engine}
}

// Engine returns the underlying HippoRAG Engine.
func (p *Provider) Engine() *Engine {
	return p.engine
}

func (p *Provider) indexEvent(ctx context.Context, sid string, event *session.Event) error {
	if event == nil {
		return nil
	}
	var textParts []string

	if event.LLMResponse.Content != nil {
		for _, part := range event.LLMResponse.Content.Parts {
			if part != nil && !part.Thought && part.Text != "" {
				textParts = append(textParts, part.Text)
			}
		}
	}

	if len(textParts) == 0 {
		return nil
	}

	fullText := strings.TrimSpace(strings.Join(textParts, "\n"))
	if fullText == "" {
		return nil
	}

	passageID := fmt.Sprintf("%s_%s", sid, event.ID)
	metadata := map[string]any{
		"session_id": sid,
		"event_id":   event.ID,
		"author":     event.Author,
		"timestamp":  event.Timestamp,
	}

	if err := p.engine.IndexDocument(ctx, passageID, fullText, metadata); err != nil {
		return fmt.Errorf("hipporag indexing failed: %w", err)
	}
	return nil
}

// AddSessionToMemory extracts turns from a session and indexes them into the hippocampal graph.
func (p *Provider) AddSessionToMemory(ctx context.Context, sess session.Session) error {
	if sess == nil || sess.Events() == nil {
		return nil
	}

	sid := sess.ID()
	for event := range sess.Events().All() {
		if err := p.indexEvent(ctx, sid, event); err != nil {
			return err
		}
	}

	return nil
}

// AddEventsToMemory incrementally indexes a batch of session events into the hippocampal graph.
func (p *Provider) AddEventsToMemory(ctx context.Context, req *adkmemory.AddEventsRequest) error {
	if req == nil {
		return fmt.Errorf("hipporag: AddEventsRequest must not be nil")
	}
	for _, event := range req.Events {
		if err := p.indexEvent(ctx, req.SessionID, event); err != nil {
			return err
		}
	}
	return nil
}

// SearchMemory retrieves associative memories and multi-hop evidence matching the query.
func (p *Provider) SearchMemory(ctx context.Context, req *adkmemory.SearchRequest) (*adkmemory.SearchResponse, error) {
	if req == nil || strings.TrimSpace(req.Query) == "" {
		return &adkmemory.SearchResponse{}, nil
	}

	topK := 5
	queryRes, err := p.engine.Query(ctx, req.Query, topK)
	if err != nil {
		return nil, fmt.Errorf("hipporag SearchMemory query error: %w", err)
	}

	resp := &adkmemory.SearchResponse{}
	for _, pass := range queryRes.Passages {
		entry := adkmemory.Entry{
			Author: "model",
			Content: &genai.Content{
				Parts: []*genai.Part{
					genai.NewPartFromText(pass.Content),
				},
			},
		}
		resp.Memories = append(resp.Memories, entry)
	}

	return resp, nil
}

func hippoMemoryCreator(_ context.Context, cfg *registry.MemoryConfig) (adkmemory.Service, error) {
	dbPath := cfg.DBPath
	if dbPath == "" {
		dbPath = cfg.DSN
	}
	if dbPath == "" {
		dbPath = ":memory:"
	}

	engineCfg := DefaultConfig()
	engineCfg.StoreOptions = store.StoreOptions{
		DBPath:     dbPath,
		EnableWAL:  cfg.EnableWAL,
		SwarmTopic: cfg.SwarmTopic,
		SwarmPort:  cfg.SwarmPort,
		Bootstrap:  cfg.Bootstrap,
	}

	if cfg.SynonymyThreshold > 0 {
		engineCfg.SynonymyThreshold = cfg.SynonymyThreshold
	}
	if cfg.DampingFactor > 0 {
		engineCfg.DampingFactor = cfg.DampingFactor
	}
	if cfg.TopK > 0 {
		engineCfg.TopK = cfg.TopK
	}

	engine, err := NewEngine(engineCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create hipporag engine: %w", err)
	}

	return NewProvider(engine), nil
}

func init() {
	registry.RegisterProvider("memory", "hipporag",
		registry.ProviderCreator[registry.MemoryConfig, adkmemory.Service](hippoMemoryCreator))
}
