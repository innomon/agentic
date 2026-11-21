package ppr

import (
	"context"
	"fmt"
	"strings"

	"github.com/innomon/agentic/pkg/hipporag/store"
)

// GraphEdge represents a directed weighted edge in the sparse graph.
type GraphEdge struct {
	Target int
	Weight float64
}

// PassageLink represents an association between an entity and a passage.
type PassageLink struct {
	PassageID string
	Weight    float64
}

// EntityLink represents an association between a passage and an entity.
type EntityLink struct {
	EntityIndex int
	EntityName  string
	Weight      float64
}

// Graph represents an in-memory sparse graph of entities, relation edges,
// and bipartite entity-passage links for Personalized PageRank computation.
type Graph struct {
	nodeToIndex map[string]int
	indexToNode []string

	// outEdges[i] is the list of outgoing weighted edges from node i.
	outEdges [][]GraphEdge

	// outWeights[i] is the sum of outgoing edge weights for node i.
	outWeights []float64

	// entityPassages[i] is the list of passages associated with entity node i.
	entityPassages [][]PassageLink

	// passageEntities maps passageID to its associated entity links.
	passageEntities map[string][]EntityLink
}

// NewGraph initializes an empty sparse graph.
func NewGraph() *Graph {
	return &Graph{
		nodeToIndex:     make(map[string]int),
		indexToNode:     make([]string, 0),
		outEdges:        make([][]GraphEdge, 0),
		outWeights:      make([]float64, 0),
		entityPassages:  make([][]PassageLink, 0),
		passageEntities: make(map[string][]EntityLink),
	}
}

// GetOrAddNode registers an entity name if not present and returns its internal index.
func (g *Graph) GetOrAddNode(name string) int {
	norm := strings.ToLower(strings.TrimSpace(name))
	if idx, exists := g.nodeToIndex[norm]; exists {
		return idx
	}
	idx := len(g.indexToNode)
	g.nodeToIndex[norm] = idx
	g.indexToNode = append(g.indexToNode, norm)
	g.outEdges = append(g.outEdges, nil)
	g.outWeights = append(g.outWeights, 0)
	g.entityPassages = append(g.entityPassages, nil)
	return idx
}

// NodeIndex returns the index of a node, or -1 if not found.
func (g *Graph) NodeIndex(name string) int {
	norm := strings.ToLower(strings.TrimSpace(name))
	if idx, exists := g.nodeToIndex[norm]; exists {
		return idx
	}
	return -1
}

// NodeName returns the entity name for a given index.
func (g *Graph) NodeName(idx int) string {
	if idx >= 0 && idx < len(g.indexToNode) {
		return g.indexToNode[idx]
	}
	return ""
}

// NumNodes returns the total number of entity nodes in the graph.
func (g *Graph) NumNodes() int {
	return len(g.indexToNode)
}

// AddBiEdge adds a bidirectional edge between two nodes with the specified weight.
func (g *Graph) AddBiEdge(uName, vName string, weight float64) {
	if weight <= 0 {
		weight = 1.0
	}
	u := g.GetOrAddNode(uName)
	v := g.GetOrAddNode(vName)
	if u == v {
		return
	}

	g.addEdge(u, v, weight)
	g.addEdge(v, u, weight)
}

func (g *Graph) addEdge(u, v int, weight float64) {
	// Check if edge already exists to update weight
	for i, edge := range g.outEdges[u] {
		if edge.Target == v {
			if weight > edge.Weight {
				g.outWeights[u] += (weight - edge.Weight)
				g.outEdges[u][i].Weight = weight
			}
			return
		}
	}
	g.outEdges[u] = append(g.outEdges[u], GraphEdge{Target: v, Weight: weight})
	g.outWeights[u] += weight
}

// LinkEntityPassage links an entity to a passage.
func (g *Graph) LinkEntityPassage(entityName, passageID string, weight float64) {
	if weight <= 0 {
		weight = 1.0
	}
	u := g.GetOrAddNode(entityName)
	pID := strings.TrimSpace(passageID)
	if pID == "" {
		return
	}

	g.entityPassages[u] = append(g.entityPassages[u], PassageLink{PassageID: pID, Weight: weight})
	g.passageEntities[pID] = append(g.passageEntities[pID], EntityLink{
		EntityIndex: u,
		EntityName:  g.indexToNode[u],
		Weight:      weight,
	})
}

// BuildFromStore loads all entities, edges, and entity-passage bipartite mappings from Store.
func BuildFromStore(ctx context.Context, s *store.Store) (*Graph, error) {
	g := NewGraph()

	// 1. Load entities
	entities, err := s.GetAllEntities(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load entities: %w", err)
	}
	for _, e := range entities {
		g.GetOrAddNode(e.Name)
	}

	// 2. Load edges
	edges, err := s.GetAllEdges(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load edges: %w", err)
	}
	for _, edge := range edges {
		g.AddBiEdge(edge.Source, edge.Target, edge.Weight)
	}

	// 3. Load entity-passage bipartite links
	links, err := s.GetAllEntityPassages(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load entity-passage links: %w", err)
	}
	for _, link := range links {
		g.LinkEntityPassage(link.EntityName, link.PassageID, link.Weight)
	}

	return g, nil
}
