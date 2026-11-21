package hipporag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/innomon/agentic/pkg/hipporag/openie"
	"github.com/innomon/agentic/pkg/hipporag/ppr"
	"github.com/innomon/agentic/pkg/hipporag/store"
	"google.golang.org/adk/v2/model"
)

// EngineConfig holds tuning and storage options for HippoRAG.
type EngineConfig struct {
	StoreOptions      store.StoreOptions
	SynonymyThreshold float64 // Default: 0.80
	DampingFactor     float64 // Default: 0.85
	MaxIterations     int     // Default: 100
	Tolerance         float64 // Default: 1e-5
	TopK              int     // Default: 5
	LLM               model.LLM
	Embedder          openie.Embedder
}

// DefaultConfig returns default HippoRAG engine configuration.
func DefaultConfig() EngineConfig {
	return EngineConfig{
		StoreOptions:      store.StoreOptions{DBPath: ":memory:"},
		SynonymyThreshold: 0.80,
		DampingFactor:     0.85,
		MaxIterations:     100,
		Tolerance:         1e-5,
		TopK:              5,
	}
}

// ScoredPassageDetail contains retrieved passage data and its associative PageRank score.
type ScoredPassageDetail struct {
	ID       string  `json:"id"`
	Content  string  `json:"content"`
	Score    float64 `json:"score"`
	Metadata string  `json:"metadata"`
}

// PathExplanation describes the associative reasoning path connecting a seed to a retrieved entity.
type PathExplanation struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Path []string `json:"path"`
}

// QueryResult encapsulates the response from HippoRAG associative multi-hop retrieval.
type QueryResult struct {
	Query        string                `json:"query"`
	SeedEntities []string              `json:"seed_entities"`
	Passages     []ScoredPassageDetail `json:"passages"`
	Explanations []PathExplanation     `json:"explanations"`
	TopEntities  []ppr.ScoredNode      `json:"top_entities"`
}

// Engine coordinates the HippoRAG hippocampal memory indexing and associative retrieval pipeline.
type Engine struct {
	store     *store.Store
	extractor *openie.Extractor
	embedder  openie.Embedder
	cfg       EngineConfig
	mu        sync.RWMutex
}

// NewEngine initializes a HippoRAG engine with the specified configuration.
func NewEngine(cfg EngineConfig) (*Engine, error) {
	if cfg.SynonymyThreshold <= 0 {
		cfg.SynonymyThreshold = 0.80
	}
	if cfg.DampingFactor <= 0 {
		cfg.DampingFactor = 0.85
	}
	if cfg.MaxIterations <= 0 {
		cfg.MaxIterations = 100
	}
	if cfg.Tolerance <= 0 {
		cfg.Tolerance = 1e-5
	}
	if cfg.TopK <= 0 {
		cfg.TopK = 5
	}

	s, err := store.OpenStore(cfg.StoreOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to open store: %w", err)
	}

	embedder := cfg.Embedder
	if embedder == nil {
		embedder = openie.NewSimpleEmbedder(64)
	}

	return &Engine{
		store:     s,
		extractor: openie.NewExtractor(cfg.LLM),
		embedder:  embedder,
		cfg:       cfg,
	}, nil
}

// Store returns the underlying store instance.
func (e *Engine) Store() *store.Store {
	return e.store
}

// Close closes the underlying storage engine.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.store != nil {
		return e.store.Close()
	}
	return nil
}

// IndexDocument indexes a text chunk into the hippocampal memory graph.
func (e *Engine) IndexDocument(ctx context.Context, id, content string, metadata map[string]any) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cleanContent := strings.TrimSpace(content)
	if cleanContent == "" {
		return nil
	}
	if id == "" {
		id = uuid.New().String()
	}

	metaJSON, _ := json.Marshal(metadata)
	if len(metaJSON) == 0 {
		metaJSON = []byte("{}")
	}

	// 1. Store passage
	p := store.Passage{
		ID:        id,
		Content:   cleanContent,
		Metadata:  string(metaJSON),
		CreatedAt: time.Now(),
	}
	if err := e.store.AddPassage(ctx, p); err != nil {
		return fmt.Errorf("failed to add passage: %w", err)
	}

	// 2. OpenIE extraction
	extRes, err := e.extractor.ExtractDocument(ctx, cleanContent)
	if err != nil {
		return fmt.Errorf("openie extraction failed: %w", err)
	}

	// 3. Upsert entities
	var entities []store.Entity
	for _, name := range extRes.Entities {
		entities = append(entities, store.Entity{Name: name, Count: 1})
	}
	if len(entities) > 0 {
		if err := e.store.UpsertEntities(ctx, entities); err != nil {
			return fmt.Errorf("failed to upsert entities: %w", err)
		}
	}

	// 4. Compute embeddings & build synonymy edges
	if e.embedder != nil && len(extRes.Entities) > 0 {
		embs, err := e.embedder.Embed(ctx, extRes.Entities)
		if err == nil && len(embs) == len(extRes.Entities) {
			for i, name := range extRes.Entities {
				_ = e.store.UpdateEntityEmbedding(ctx, name, embs[i])
			}

			allWithEmbs, err := e.store.GetEntitiesWithEmbeddings(ctx)
			if err == nil && len(allWithEmbs) > 1 {
				synEdges := openie.BuildSynonymyEdges(allWithEmbs, e.cfg.SynonymyThreshold)
				if len(synEdges) > 0 {
					_ = e.store.AddEdges(ctx, synEdges)
				}
			}
		}
	}

	// 5. Store relation edges
	var edges []store.Edge
	for _, tr := range extRes.Triples {
		edges = append(edges, store.Edge{
			Source:   tr.Subject,
			Target:   tr.Object,
			Relation: tr.Predicate,
			Weight:   tr.Weight,
		})
	}
	if len(edges) > 0 {
		if err := e.store.AddEdges(ctx, edges); err != nil {
			return fmt.Errorf("failed to add relation edges: %w", err)
		}
	}

	// 6. Link entities to passage
	var links []store.EntityPassage
	for _, ent := range extRes.Entities {
		links = append(links, store.EntityPassage{
			EntityName: ent,
			PassageID:  id,
			Weight:     1.0,
		})
	}
	if len(links) > 0 {
		if err := e.store.BatchLinkEntityPassages(ctx, links); err != nil {
			return fmt.Errorf("failed to link entity passages: %w", err)
		}
	}

	return nil
}

// Query performs associative retrieval across the hippocampal graph.
func (e *Engine) Query(ctx context.Context, queryText string, topK int) (*QueryResult, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	cleanQuery := strings.TrimSpace(queryText)
	if cleanQuery == "" {
		return &QueryResult{}, nil
	}
	if topK <= 0 {
		topK = e.cfg.TopK
	}

	// 1. Extract query entities
	queryEntities, err := e.extractor.ExtractQueryEntities(ctx, cleanQuery)
	if err != nil {
		return nil, fmt.Errorf("query entity extraction failed: %w", err)
	}

	// 2. Generate embeddings for query entities
	var queryEmbs [][]float32
	if e.embedder != nil && len(queryEntities) > 0 {
		queryEmbs, _ = e.embedder.Embed(ctx, queryEntities)
	}

	// 3. Match seeds against graph entities
	graphEntities, err := e.store.GetAllEntities(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve graph entities: %w", err)
	}

	seeds := openie.MatchSeeds(queryEntities, queryEmbs, graphEntities, e.cfg.SynonymyThreshold)

	// 4. Build in-memory sparse graph
	graph, err := ppr.BuildFromStore(ctx, e.store)
	if err != nil {
		return nil, fmt.Errorf("failed to build graph from store: %w", err)
	}

	// 5. Run Personalized PageRank
	pprOpts := ppr.PPROptions{
		DampingFactor: e.cfg.DampingFactor,
		MaxIterations: e.cfg.MaxIterations,
		Tolerance:     e.cfg.Tolerance,
		Pooling:       "sum",
	}
	pprRes := graph.ComputePersonalizedPageRank(seeds, pprOpts)

	// 6. Select top passages
	numPassages := len(pprRes.PassageScores)
	if numPassages > topK {
		numPassages = topK
	}

	var passageIDs []string
	passageScoreMap := make(map[string]float64)
	for i := 0; i < numPassages; i++ {
		sp := pprRes.PassageScores[i]
		passageIDs = append(passageIDs, sp.PassageID)
		passageScoreMap[sp.PassageID] = sp.Score
	}

	passages, err := e.store.GetPassages(ctx, passageIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch passages: %w", err)
	}

	var scoredPassages []ScoredPassageDetail
	for _, p := range passages {
		scoredPassages = append(scoredPassages, ScoredPassageDetail{
			ID:       p.ID,
			Content:  p.Content,
			Score:    passageScoreMap[p.ID],
			Metadata: p.Metadata,
		})
	}

	// 7. Explanations: connect seed entities to retrieved passage entities
	var explanations []PathExplanation
	explanationSeen := make(map[string]bool)

	for _, p := range scoredPassages {
		pEnts, _ := e.store.GetEntitiesForPassage(ctx, p.ID)
		for seed := range seeds {
			for _, target := range pEnts {
				targetName := target.EntityName
				if strings.EqualFold(seed, targetName) {
					continue
				}
				key := seed + "->" + targetName
				if explanationSeen[key] {
					continue
				}
				path := graph.FindShortestPath(seed, targetName, 4)
				if len(path) > 1 {
					explanationSeen[key] = true
					explanations = append(explanations, PathExplanation{
						From: seed,
						To:   targetName,
						Path: path,
					})
				}
			}
		}
	}

	// Top entities
	numEntities := len(pprRes.NodeScores)
	if numEntities > 10 {
		numEntities = 10
	}
	topEntities := pprRes.NodeScores[:numEntities]

	return &QueryResult{
		Query:        cleanQuery,
		SeedEntities: queryEntities,
		Passages:     scoredPassages,
		Explanations: explanations,
		TopEntities:  topEntities,
	}, nil
}
