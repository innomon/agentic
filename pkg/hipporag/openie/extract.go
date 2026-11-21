package openie

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// Triple represents an OpenIE (subject, predicate, object) knowledge triple.
type Triple struct {
	Subject   string  `json:"subject"`
	Predicate string  `json:"predicate"`
	Object    string  `json:"object"`
	Weight    float64 `json:"weight,omitempty"`
}

// ExtractionResult contains extracted entities and relation triples from text.
type ExtractionResult struct {
	Entities []string `json:"entities"`
	Triples  []Triple `json:"triples"`
}

const documentExtractionPrompt = `You are a neurobiologically-inspired Open Information Extraction (OpenIE) engine.
Your task is to extract named entities, key concepts, and factual relation triples from the passage.
Extract facts as (subject, predicate, object) triples.
Normalize entity names into concise, canonical lowercase noun phrases (e.g. "aristotle", "ancient greece", "theory of forms").

Respond ONLY with valid JSON in this exact structure:
{
  "entities": ["entity1", "entity2", ...],
  "triples": [
    {"subject": "entity1", "predicate": "relation_phrase", "object": "entity2"}
  ]
}

Passage:
%s`

const queryExtractionPrompt = `You are an associative query analyzer.
Your task is to identify and extract the core seed entities and key concepts mentioned in the user's question.
Normalize them into concise lowercase noun phrases.

Respond ONLY with valid JSON in this exact structure:
{
  "entities": ["entity1", "entity2", ...]
}

Question:
%s`

// Extractor uses an LLM to extract entities and relation triples from text.
type Extractor struct {
	llm model.LLM
}

// NewExtractor creates an Extractor using the provided LLM.
func NewExtractor(llm model.LLM) *Extractor {
	return &Extractor{llm: llm}
}

// ExtractDocument extracts entities and OpenIE triples from document passage text.
func (e *Extractor) ExtractDocument(ctx context.Context, text string) (*ExtractionResult, error) {
	cleanText := strings.TrimSpace(text)
	if cleanText == "" {
		return &ExtractionResult{}, nil
	}

	if e.llm == nil {
		return HeuristicExtract(cleanText), nil
	}

	prompt := fmt.Sprintf(documentExtractionPrompt, cleanText)
	req := &model.LLMRequest{
		Contents: []*genai.Content{
			{
				Role:  "user",
				Parts: []*genai.Part{genai.NewPartFromText(prompt)},
			},
		},
	}

	var rawResponse string
	for resp, err := range e.llm.GenerateContent(ctx, req, false) {
		if err != nil {
			return HeuristicExtract(cleanText), nil
		}
		if resp != nil && resp.Content != nil {
			for _, part := range resp.Content.Parts {
				if part.Text != "" {
					rawResponse += part.Text
				}
			}
		}
	}

	res, err := ParseExtractionJSON(rawResponse)
	if err != nil || len(res.Entities) == 0 {
		return HeuristicExtract(cleanText), nil
	}
	return res, nil
}

// ExtractQueryEntities extracts seed concepts from a user query string.
func (e *Extractor) ExtractQueryEntities(ctx context.Context, query string) ([]string, error) {
	cleanQuery := strings.TrimSpace(query)
	if cleanQuery == "" {
		return nil, nil
	}

	if e.llm == nil {
		return HeuristicQueryEntities(cleanQuery), nil
	}

	prompt := fmt.Sprintf(queryExtractionPrompt, cleanQuery)
	req := &model.LLMRequest{
		Contents: []*genai.Content{
			{
				Role:  "user",
				Parts: []*genai.Part{genai.NewPartFromText(prompt)},
			},
		},
	}

	var rawResponse string
	for resp, err := range e.llm.GenerateContent(ctx, req, false) {
		if err != nil {
			return HeuristicQueryEntities(cleanQuery), nil
		}
		if resp != nil && resp.Content != nil {
			for _, part := range resp.Content.Parts {
				if part.Text != "" {
					rawResponse += part.Text
				}
			}
		}
	}

	entities, err := ParseQueryEntitiesJSON(rawResponse)
	if err != nil || len(entities) == 0 {
		return HeuristicQueryEntities(cleanQuery), nil
	}
	return entities, nil
}

// StripJSONFences removes markdown code block fences (e.g. ```json ... ```) from raw LLM output.
func StripJSONFences(raw string) string {
	raw = strings.TrimSpace(raw)
	fenceRegex := regexp.MustCompile("(?s)^```(?:json)?\\s*(.*?)\\s*```$")
	if match := fenceRegex.FindStringSubmatch(raw); len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	// Also attempt to find the first '{' and last '}'
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start != -1 && end != -1 && end > start {
		return strings.TrimSpace(raw[start : end+1])
	}
	return raw
}

// ParseExtractionJSON parses structured JSON containing entities and relation triples.
func ParseExtractionJSON(raw string) (*ExtractionResult, error) {
	cleaned := StripJSONFences(raw)
	var intermediate struct {
		Entities []string `json:"entities"`
		Triples  []Triple `json:"triples"`
	}

	if err := json.Unmarshal([]byte(cleaned), &intermediate); err != nil {
		return nil, fmt.Errorf("failed to unmarshal OpenIE JSON: %w", err)
	}

	entitySet := make(map[string]bool)
	var normalizedEntities []string
	for _, ent := range intermediate.Entities {
		norm := NormalizeEntity(ent)
		if norm != "" && !entitySet[norm] {
			entitySet[norm] = true
			normalizedEntities = append(normalizedEntities, norm)
		}
	}

	var normalizedTriples []Triple
	for _, tr := range intermediate.Triples {
		s := NormalizeEntity(tr.Subject)
		o := NormalizeEntity(tr.Object)
		p := strings.ToLower(strings.TrimSpace(tr.Predicate))
		if s != "" && o != "" && p != "" {
			w := tr.Weight
			if w <= 0 {
				w = 1.0
			}
			normalizedTriples = append(normalizedTriples, Triple{
				Subject:   s,
				Predicate: p,
				Object:    o,
				Weight:    w,
			})
			if !entitySet[s] {
				entitySet[s] = true
				normalizedEntities = append(normalizedEntities, s)
			}
			if !entitySet[o] {
				entitySet[o] = true
				normalizedEntities = append(normalizedEntities, o)
			}
		}
	}

	return &ExtractionResult{
		Entities: normalizedEntities,
		Triples:  normalizedTriples,
	}, nil
}

// ParseQueryEntitiesJSON parses JSON containing query entity seed concepts.
func ParseQueryEntitiesJSON(raw string) ([]string, error) {
	cleaned := StripJSONFences(raw)
	var intermediate struct {
		Entities []string `json:"entities"`
	}
	if err := json.Unmarshal([]byte(cleaned), &intermediate); err != nil {
		return nil, fmt.Errorf("failed to unmarshal query entities JSON: %w", err)
	}

	entitySet := make(map[string]bool)
	var result []string
	for _, ent := range intermediate.Entities {
		norm := NormalizeEntity(ent)
		if norm != "" && !entitySet[norm] {
			entitySet[norm] = true
			result = append(result, norm)
		}
	}
	return result, nil
}

// NormalizeEntity canonicalizes an entity string into lowercase with trimmed punctuation.
func NormalizeEntity(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, `"'.,;:!?()[]{}*`)
	return strings.Join(strings.Fields(s), " ")
}

// HeuristicExtract performs regex and phrase-based extraction when LLM is unavailable.
func HeuristicExtract(text string) *ExtractionResult {
	words := strings.Fields(text)
	entityMap := make(map[string]bool)
	var entities []string

	// Simple heuristic: extract capitalized n-grams or quoted strings
	reQuoted := regexp.MustCompile(`"([^"]+)"`)
	matches := reQuoted.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if len(m) > 1 {
			norm := NormalizeEntity(m[1])
			if norm != "" && !entityMap[norm] {
				entityMap[norm] = true
				entities = append(entities, norm)
			}
		}
	}

	// Extract consecutive capitalized words (named entities)
	var currEntity []string
	for _, w := range words {
		wClean := strings.Trim(w, `.,;:!?()[]{}`)
		if len(wClean) > 0 && unicode.IsUpper(rune(wClean[0])) {
			currEntity = append(currEntity, wClean)
		} else {
			if len(currEntity) > 0 {
				ent := NormalizeEntity(strings.Join(currEntity, " "))
				if len(ent) > 2 && !entityMap[ent] {
					entityMap[ent] = true
					entities = append(entities, ent)
				}
				currEntity = nil
			}
		}
	}
	if len(currEntity) > 0 {
		ent := NormalizeEntity(strings.Join(currEntity, " "))
		if len(ent) > 2 && !entityMap[ent] {
			entityMap[ent] = true
			entities = append(entities, ent)
		}
	}

	// Generate chain triples between consecutive extracted entities
	var triples []Triple
	for i := 0; i < len(entities)-1; i++ {
		triples = append(triples, Triple{
			Subject:   entities[i],
			Predicate: "associated_with",
			Object:    entities[i+1],
			Weight:    1.0,
		})
	}

	return &ExtractionResult{
		Entities: entities,
		Triples:  triples,
	}
}

// HeuristicQueryEntities extracts potential seed terms from a search query.
func HeuristicQueryEntities(query string) []string {
	res := HeuristicExtract(query)
	if len(res.Entities) > 0 {
		return res.Entities
	}

	// Fallback to non-stopword tokens
	stopwords := map[string]bool{
		"what": true, "who": true, "where": true, "when": true, "how": true,
		"why": true, "is": true, "are": true, "was": true, "were": true,
		"the": true, "a": true, "an": true, "in": true, "of": true, "to": true,
		"and": true, "did": true, "does": true, "do": true,
	}

	words := strings.Fields(query)
	var entities []string
	for _, w := range words {
		norm := NormalizeEntity(w)
		if norm != "" && !stopwords[norm] && len(norm) > 2 {
			entities = append(entities, norm)
		}
	}
	return entities
}
