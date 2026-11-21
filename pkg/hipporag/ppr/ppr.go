package ppr

import (
	"math"
	"sort"
	"strings"
)

// PPROptions configures the Personalized PageRank algorithm.
type PPROptions struct {
	DampingFactor float64 // Alpha (default: 0.85)
	MaxIterations int     // Default: 100
	Tolerance     float64 // Epsilon (default: 1e-5)
	Pooling       string  // Passage scoring: "sum" or "max" (default: "sum")
}

// DefaultOptions returns standard HippoRAG PageRank parameters.
func DefaultOptions() PPROptions {
	return PPROptions{
		DampingFactor: 0.85,
		MaxIterations: 100,
		Tolerance:     1e-5,
		Pooling:       "sum",
	}
}

// ScoredNode represents an entity node and its steady-state PageRank score.
type ScoredNode struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// ScoredPassage represents a passage and its aggregated relevance score.
type ScoredPassage struct {
	PassageID string  `json:"passage_id"`
	Score     float64 `json:"score"`
}

// PPRResult contains the result of Personalized PageRank spreading activation.
type PPRResult struct {
	NodeScores    []ScoredNode    `json:"node_scores"`
	PassageScores []ScoredPassage `json:"passage_scores"`
	Iterations    int             `json:"iterations"`
	Converged     bool            `json:"converged"`
	RawNodeScores map[string]float64
}

// ComputePersonalizedPageRank executes power iteration on the graph using the provided seed nodes.
func (g *Graph) ComputePersonalizedPageRank(seeds map[string]float64, opts PPROptions) *PPRResult {
	if opts.DampingFactor <= 0 || opts.DampingFactor >= 1 {
		opts.DampingFactor = 0.85
	}
	if opts.MaxIterations <= 0 {
		opts.MaxIterations = 100
	}
	if opts.Tolerance <= 0 {
		opts.Tolerance = 1e-5
	}

	n := g.NumNodes()
	if n == 0 {
		return &PPRResult{
			NodeScores:    nil,
			PassageScores: nil,
			Iterations:    0,
			Converged:     true,
			RawNodeScores: make(map[string]float64),
		}
	}

	// 1. Build personalization vector p
	p := make([]float64, n)
	totalSeedWeight := 0.0

	for name, weight := range seeds {
		norm := strings.ToLower(strings.TrimSpace(name))
		idx := g.NodeIndex(norm)
		if idx >= 0 && weight > 0 {
			p[idx] += weight
			totalSeedWeight += weight
		}
	}

	if totalSeedWeight > 0 {
		for i := range p {
			p[i] /= totalSeedWeight
		}
	} else {
		// Fallback to uniform distribution if no seeds matched
		uniform := 1.0 / float64(n)
		for i := range p {
			p[i] = uniform
		}
	}

	// 2. Power Iteration
	r := make([]float64, n)
	copy(r, p)
	nextR := make([]float64, n)

	alpha := opts.DampingFactor
	oneMinusAlpha := 1.0 - alpha
	converged := false
	iter := 0

	for iter = 0; iter < opts.MaxIterations; iter++ {
		for i := range nextR {
			nextR[i] = 0
		}

		danglingMass := 0.0
		for u := 0; u < n; u++ {
			rU := r[u]
			if rU == 0 {
				continue
			}
			wU := g.outWeights[u]
			if wU == 0 {
				danglingMass += rU
				continue
			}

			// Distribute activation across outgoing neighbors
			for _, edge := range g.outEdges[u] {
				nextR[edge.Target] += alpha * rU * (edge.Weight / wU)
			}
		}

		// Add restart vector and redistributed dangling mass
		danglingFactor := alpha * danglingMass
		diff := 0.0
		for i := 0; i < n; i++ {
			nextR[i] += (oneMinusAlpha + danglingFactor) * p[i]
			diff += math.Abs(nextR[i] - r[i])
		}

		copy(r, nextR)

		if diff < opts.Tolerance {
			converged = true
			iter++
			break
		}
	}

	// 3. Collect Node Scores
	nodeScores := make([]ScoredNode, n)
	rawMap := make(map[string]float64, n)
	for i := 0; i < n; i++ {
		name := g.indexToNode[i]
		score := r[i]
		nodeScores[i] = ScoredNode{Name: name, Score: score}
		rawMap[name] = score
	}

	sort.Slice(nodeScores, func(i, j int) bool {
		return nodeScores[i].Score > nodeScores[j].Score
	})

	// 4. Aggregate Passage Scores
	passageScores := g.ScorePassages(r, opts.Pooling)

	return &PPRResult{
		NodeScores:    nodeScores,
		PassageScores: passageScores,
		Iterations:    iter,
		Converged:     converged,
		RawNodeScores: rawMap,
	}
}

// ScorePassages aggregates steady-state node PageRank scores to passages.
func (g *Graph) ScorePassages(r []float64, pooling string) []ScoredPassage {
	if len(g.passageEntities) == 0 {
		return nil
	}

	useMax := strings.ToLower(pooling) == "max"
	scores := make([]ScoredPassage, 0, len(g.passageEntities))

	for pid, entities := range g.passageEntities {
		var passScore float64
		if useMax {
			maxVal := 0.0
			for _, e := range entities {
				val := r[e.EntityIndex] * e.Weight
				if val > maxVal {
					maxVal = val
				}
			}
			passScore = maxVal
		} else {
			// Sum pooling
			sumVal := 0.0
			for _, e := range entities {
				sumVal += r[e.EntityIndex] * e.Weight
			}
			passScore = sumVal
		}

		scores = append(scores, ScoredPassage{
			PassageID: pid,
			Score:     passScore,
		})
	}

	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	return scores
}

// Path represents an explanatory connection between query seeds and target passages/entities.
type Path struct {
	Nodes  []string `json:"nodes"`
	Weight float64  `json:"weight"`
}

// FindShortestPath performs BFS to find the shortest explanation path between start and end entities.
func (g *Graph) FindShortestPath(startName, endName string, maxHops int) []string {
	start := g.NodeIndex(startName)
	end := g.NodeIndex(endName)
	if start < 0 || end < 0 {
		return nil
	}
	if start == end {
		return []string{g.indexToNode[start]}
	}
	if maxHops <= 0 {
		maxHops = 4
	}

	queue := [][]int{{start}}
	visited := make(map[int]bool)
	visited[start] = true

	for len(queue) > 0 {
		currPath := queue[0]
		queue = queue[1:]

		curr := currPath[len(currPath)-1]
		if len(currPath) > maxHops+1 {
			continue
		}

		for _, edge := range g.outEdges[curr] {
			nxt := edge.Target
			if nxt == end {
				resIdxs := append(currPath, nxt)
				resNames := make([]string, len(resIdxs))
				for i, idx := range resIdxs {
					resNames[i] = g.indexToNode[idx]
				}
				return resNames
			}
			if !visited[nxt] {
				visited[nxt] = true
				newPath := make([]int, len(currPath)+1)
				copy(newPath, currPath)
				newPath[len(currPath)] = nxt
				queue = append(queue, newPath)
			}
		}
	}

	return nil
}
