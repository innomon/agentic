package openie

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"strings"

	"github.com/innomon/agentic/pkg/hipporag/store"
)

// Embedder computes dense vector embeddings for input text strings.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// CosineSimilarity calculates the cosine similarity between two float32 vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		ai := float64(a[i])
		bi := float64(b[i])
		dot += ai * bi
		normA += ai * ai
		normB += bi * bi
	}
	if normA <= 0 || normB <= 0 {
		return 0
	}
	sim := dot / (math.Sqrt(normA) * math.Sqrt(normB))
	if math.IsNaN(sim) {
		return 0
	}
	if sim > 1.0 {
		sim = 1.0
	} else if sim < -1.0 {
		sim = -1.0
	}
	return sim
}

// BuildSynonymyEdges compares all entity embedding pairs and generates bidirectional
// SYNONYM edges for entity pairs meeting or exceeding the cosine similarity threshold tau.
func BuildSynonymyEdges(entities []store.Entity, threshold float64) []store.Edge {
	if threshold <= 0 {
		threshold = 0.80
	}

	var edges []store.Edge
	n := len(entities)

	for i := 0; i < n; i++ {
		e1 := entities[i]
		if len(e1.Embedding) == 0 {
			continue
		}
		for j := i + 1; j < n; j++ {
			e2 := entities[j]
			if len(e2.Embedding) == 0 {
				continue
			}

			sim := CosineSimilarity(e1.Embedding, e2.Embedding)
			if sim >= threshold {
				edges = append(edges, store.Edge{
					Source:   e1.Name,
					Target:   e2.Name,
					Relation: "SYNONYM",
					Weight:   sim,
				})
			}
		}
	}

	return edges
}

// MatchSeeds computes lexical and semantic similarities between query entities and graph entities,
// generating a weighted seed map for Personalized PageRank spreading activation.
func MatchSeeds(
	queryEntities []string,
	queryEmbeddings [][]float32,
	graphEntities []store.Entity,
	threshold float64,
) map[string]float64 {
	if threshold <= 0 {
		threshold = 0.70
	}

	seeds := make(map[string]float64)

	// Build index of graph entity names and embeddings
	graphEntityMap := make(map[string]store.Entity)
	for _, ge := range graphEntities {
		normName := strings.ToLower(strings.TrimSpace(ge.Name))
		graphEntityMap[normName] = ge
	}

	// 1. Lexical exact matches
	for _, qe := range queryEntities {
		normQE := strings.ToLower(strings.TrimSpace(qe))
		if _, exists := graphEntityMap[normQE]; exists {
			seeds[normQE] = 1.0
		}
	}

	// 2. Semantic vector matches via query embeddings
	if len(queryEmbeddings) == len(queryEntities) {
		for i, qEmb := range queryEmbeddings {
			if len(qEmb) == 0 {
				continue
			}
			for _, ge := range graphEntities {
				if len(ge.Embedding) == 0 {
					continue
				}
				sim := CosineSimilarity(qEmb, ge.Embedding)
				normName := strings.ToLower(strings.TrimSpace(ge.Name))
				if sim >= threshold {
					if sim > seeds[normName] {
						seeds[normName] = sim
					}
				}
			}
			_ = i
		}
	}

	return seeds
}

// SimpleDeterministicEmbedder generates consistent, normalized bag-of-ngrams / hash embeddings
// for local testing and offline execution without external API dependencies.
type SimpleDeterministicEmbedder struct {
	dim int
}

// NewSimpleEmbedder returns an offline deterministic embedder of the specified dimensionality.
func NewSimpleEmbedder(dim int) *SimpleDeterministicEmbedder {
	if dim <= 0 {
		dim = 64
	}
	return &SimpleDeterministicEmbedder{dim: dim}
}

// Embed generates deterministic vector embeddings for input strings.
func (e *SimpleDeterministicEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for idx, text := range texts {
		vec := make([]float32, e.dim)
		normText := strings.ToLower(strings.TrimSpace(text))
		words := strings.Fields(normText)

		for _, w := range words {
			h := sha256.Sum256([]byte(w))
			for i := 0; i < e.dim; i++ {
				offset := (i * 2) % (len(h) - 2)
				val := int16(binary.LittleEndian.Uint16(h[offset : offset+2]))
				vec[i] += float32(val) / 32768.0
			}
		}

		// Normalize vector to unit length
		var norm float64
		for _, v := range vec {
			norm += float64(v * v)
		}
		if norm > 0 {
			invNorm := float32(1.0 / math.Sqrt(norm))
			for i := range vec {
				vec[i] *= invNorm
			}
		}

		result[idx] = vec
	}
	return result, nil
}
