package store

import (
	"context"
	"math"
	"testing"
)

func TestStore_PassagesAndEntities(t *testing.T) {
	ctx := context.Background()
	s, err := OpenStore(StoreOptions{DBPath: ":memory:"})
	if err != nil {
		t.Fatalf("OpenStore failed: %v", err)
	}
	defer s.Close()

	// 1. Passages
	p1 := Passage{
		ID:       "p1",
		Content:  "The hippocampus is critical for episodic memory and spatial navigation.",
		Metadata: `{"source":"neuroscience_review"}`,
	}
	if err := s.AddPassage(ctx, p1); err != nil {
		t.Fatalf("AddPassage failed: %v", err)
	}

	gotP1, err := s.GetPassage(ctx, "p1")
	if err != nil {
		t.Fatalf("GetPassage failed: %v", err)
	}
	if gotP1 == nil || gotP1.Content != p1.Content {
		t.Fatalf("Expected content %q, got %v", p1.Content, gotP1)
	}

	// Batch passages
	batch := []Passage{
		{ID: "p2", Content: "Personalized PageRank propagates activation across graph nodes."},
		{ID: "p3", Content: "Synonymy links bridge conceptual gaps using dense vector embeddings."},
	}
	if err := s.AddPassages(ctx, batch); err != nil {
		t.Fatalf("AddPassages failed: %v", err)
	}

	allP, err := s.ListPassages(ctx)
	if err != nil {
		t.Fatalf("ListPassages failed: %v", err)
	}
	if len(allP) != 3 {
		t.Fatalf("Expected 3 passages, got %d", len(allP))
	}

	// 2. Entities & Embeddings
	emb := []float32{0.12, -0.45, 0.78, 0.99}
	e1 := Entity{
		Name:      "hippocampus",
		Count:     1,
		Embedding: emb,
	}
	if err := s.UpsertEntity(ctx, e1); err != nil {
		t.Fatalf("UpsertEntity failed: %v", err)
	}

	// Upsert again to verify count increment
	if err := s.UpsertEntity(ctx, Entity{Name: "hippocampus", Count: 2}); err != nil {
		t.Fatalf("Second UpsertEntity failed: %v", err)
	}

	gotE1, err := s.GetEntity(ctx, "hippocampus")
	if err != nil {
		t.Fatalf("GetEntity failed: %v", err)
	}
	if gotE1 == nil {
		t.Fatalf("Expected entity 'hippocampus', got nil")
	}
	if gotE1.Count != 3 {
		t.Fatalf("Expected entity count 3, got %d", gotE1.Count)
	}
	if len(gotE1.Embedding) != len(emb) {
		t.Fatalf("Expected embedding len %d, got %d", len(emb), len(gotE1.Embedding))
	}
	for i := range emb {
		if math.Abs(float64(gotE1.Embedding[i]-emb[i])) > 1e-6 {
			t.Errorf("Embedding mismatch at index %d: expected %f, got %f", i, emb[i], gotE1.Embedding[i])
		}
	}

	// 3. Edges
	edge1 := Edge{
		Source:   "hippocampus",
		Target:   "episodic memory",
		Relation: "critical_for",
		Weight:   1.0,
	}
	edge2 := Edge{
		Source:   "hippocampus",
		Target:   "spatial navigation",
		Relation: "enables",
		Weight:   1.0,
	}
	if err := s.AddEdges(ctx, []Edge{edge1, edge2}); err != nil {
		t.Fatalf("AddEdges failed: %v", err)
	}

	edges, err := s.GetEdgesForEntity(ctx, "hippocampus")
	if err != nil {
		t.Fatalf("GetEdgesForEntity failed: %v", err)
	}
	if len(edges) != 2 {
		t.Fatalf("Expected 2 edges for hippocampus, got %d", len(edges))
	}

	// 4. Entity-Passage bipartite links
	links := []EntityPassage{
		{EntityName: "hippocampus", PassageID: "p1", Weight: 1.0},
		{EntityName: "episodic memory", PassageID: "p1", Weight: 1.0},
		{EntityName: "spatial navigation", PassageID: "p1", Weight: 1.0},
	}
	if err := s.BatchLinkEntityPassages(ctx, links); err != nil {
		t.Fatalf("BatchLinkEntityPassages failed: %v", err)
	}

	epP1, err := s.GetEntitiesForPassage(ctx, "p1")
	if err != nil {
		t.Fatalf("GetEntitiesForPassage failed: %v", err)
	}
	if len(epP1) != 3 {
		t.Fatalf("Expected 3 entities for p1, got %d", len(epP1))
	}

	epHippo, err := s.GetPassagesForEntity(ctx, "hippocampus")
	if err != nil {
		t.Fatalf("GetPassagesForEntity failed: %v", err)
	}
	if len(epHippo) != 1 || epHippo[0].PassageID != "p1" {
		t.Fatalf("Expected passage p1 for hippocampus, got %v", epHippo)
	}
}

func TestStore_Float32Conversion(t *testing.T) {
	orig := []float32{0.0, 1.234, -56.78, 99999.9}
	bytes := Float32SliceToBytes(orig)
	if len(bytes) != len(orig)*4 {
		t.Fatalf("Expected %d bytes, got %d", len(orig)*4, len(bytes))
	}
	restored := BytesToFloat32Slice(bytes)
	if len(restored) != len(orig) {
		t.Fatalf("Expected %d restored floats, got %d", len(orig), len(restored))
	}
	for i := range orig {
		if restored[i] != orig[i] {
			t.Errorf("Mismatch at %d: %v vs %v", i, orig[i], restored[i])
		}
	}
}
