package openie

import (
	"context"
	"math"
	"testing"

	"github.com/innomon/agentic/pkg/hipporag/store"
)

func TestOpenIE_ParseExtractionJSON(t *testing.T) {
	rawJSON := "```json\n" + `{
  "entities": ["Albert Einstein", "Theory of Relativity", "Nobel Prize"],
  "triples": [
    {"subject": "Albert Einstein", "predicate": "developed", "object": "Theory of Relativity"},
    {"subject": "Albert Einstein", "predicate": "won", "object": "Nobel Prize"}
  ]
}` + "\n```"

	res, err := ParseExtractionJSON(rawJSON)
	if err != nil {
		t.Fatalf("ParseExtractionJSON failed: %v", err)
	}

	if len(res.Entities) != 3 {
		t.Fatalf("Expected 3 entities, got %d", len(res.Entities))
	}
	if len(res.Triples) != 2 {
		t.Fatalf("Expected 2 triples, got %d", len(res.Triples))
	}

	if res.Triples[0].Subject != "albert einstein" || res.Triples[0].Object != "theory of relativity" {
		t.Errorf("Unexpected triple 0: %+v", res.Triples[0])
	}
}

func TestOpenIE_ParseQueryEntitiesJSON(t *testing.T) {
	rawJSON := `{
  "entities": ["Quantum Entanglement", "Erwin Schrodinger"]
}`
	entities, err := ParseQueryEntitiesJSON(rawJSON)
	if err != nil {
		t.Fatalf("ParseQueryEntitiesJSON failed: %v", err)
	}
	if len(entities) != 2 {
		t.Fatalf("Expected 2 entities, got %d", len(entities))
	}
	if entities[0] != "quantum entanglement" || entities[1] != "erwin schrodinger" {
		t.Errorf("Unexpected entities: %v", entities)
	}
}

func TestOpenIE_HeuristicFallback(t *testing.T) {
	text := "Aristotle studied under Plato at the Academy in Athens."
	res := HeuristicExtract(text)
	if len(res.Entities) == 0 {
		t.Fatalf("Expected heuristic entities, got 0")
	}

	foundAristotle := false
	for _, e := range res.Entities {
		if e == "aristotle" {
			foundAristotle = true
			break
		}
	}
	if !foundAristotle {
		t.Errorf("Expected 'aristotle' in heuristic entities: %v", res.Entities)
	}
}

func TestSynonymy_CosineSimilarity(t *testing.T) {
	v1 := []float32{1.0, 0.0, 0.0}
	v2 := []float32{1.0, 0.0, 0.0}
	v3 := []float32{0.0, 1.0, 0.0}
	v4 := []float32{-1.0, 0.0, 0.0}

	simIdentical := CosineSimilarity(v1, v2)
	if math.Abs(simIdentical-1.0) > 1e-6 {
		t.Errorf("Expected 1.0 for identical vectors, got %f", simIdentical)
	}

	simOrthogonal := CosineSimilarity(v1, v3)
	if math.Abs(simOrthogonal-0.0) > 1e-6 {
		t.Errorf("Expected 0.0 for orthogonal vectors, got %f", simOrthogonal)
	}

	simOpposite := CosineSimilarity(v1, v4)
	if math.Abs(simOpposite-(-1.0)) > 1e-6 {
		t.Errorf("Expected -1.0 for opposite vectors, got %f", simOpposite)
	}
}

func TestSynonymy_BuildEdgesAndMatchSeeds(t *testing.T) {
	ctx := context.Background()
	embedder := NewSimpleEmbedder(32)

	texts := []string{
		"machine learning",
		"artificial intelligence",
		"deep learning",
		"culinary arts",
	}

	embs, err := embedder.Embed(ctx, texts)
	if err != nil {
		t.Fatalf("Embed failed: %v", err)
	}

	entities := []store.Entity{
		{Name: "machine learning", Embedding: embs[0]},
		{Name: "artificial intelligence", Embedding: embs[1]},
		{Name: "deep learning", Embedding: embs[2]},
		{Name: "culinary arts", Embedding: embs[3]},
	}

	// Build synonymy edges with a moderate threshold
	edges := BuildSynonymyEdges(entities, 0.20)
	t.Logf("Generated %d synonymy edges", len(edges))

	// Match seeds
	queryEntities := []string{"machine learning", "robotics"}
	qEmbs, err := embedder.Embed(ctx, queryEntities)
	if err != nil {
		t.Fatalf("Embed query failed: %v", err)
	}

	seeds := MatchSeeds(queryEntities, qEmbs, entities, 0.20)

	// "machine learning" should have exact lexical match weight 1.0
	if math.Abs(seeds["machine learning"]-1.0) > 1e-6 {
		t.Errorf("Expected weight 1.0 for 'machine learning', got %f", seeds["machine learning"])
	}
}
