package ppr

import (
	"math"
	"testing"
)

func TestPPR_ConvergenceAndConservation(t *testing.T) {
	g := NewGraph()

	// Triangle graph
	g.AddBiEdge("A", "B", 1.0)
	g.AddBiEdge("B", "C", 1.0)
	g.AddBiEdge("C", "A", 1.0)

	seeds := map[string]float64{
		"A": 1.0,
	}

	opts := DefaultOptions()
	res := g.ComputePersonalizedPageRank(seeds, opts)

	if !res.Converged {
		t.Fatalf("Expected PPR to converge within %d iterations, took %d", opts.MaxIterations, res.Iterations)
	}

	// Verify probability conservation (sum of r == 1.0)
	sum := 0.0
	for _, node := range res.NodeScores {
		sum += node.Score
	}

	if math.Abs(sum-1.0) > 1e-5 {
		t.Errorf("Expected sum of scores ~1.0, got %f", sum)
	}

	// Node A should have highest score because it is the seed node
	if res.NodeScores[0].Name != "a" {
		t.Errorf("Expected node 'a' to have highest score, got '%s'", res.NodeScores[0].Name)
	}
	// Nodes B and C should have equal scores due to symmetry
	scoreB := res.RawNodeScores["b"]
	scoreC := res.RawNodeScores["c"]
	if math.Abs(scoreB-scoreC) > 1e-5 {
		t.Errorf("Expected symmetric scores for B and C, got B=%f, C=%f", scoreB, scoreC)
	}
}

func TestPPR_MultiHopRetrieval(t *testing.T) {
	g := NewGraph()

	// Build multi-hop graph:
	// Aristotle -- Plato -- Academy -- Athens
	// Unrelated: Quantum -- Particles
	g.AddBiEdge("Aristotle", "Plato", 1.0)
	g.AddBiEdge("Plato", "Academy", 1.0)
	g.AddBiEdge("Academy", "Athens", 1.0)
	g.AddBiEdge("Quantum", "Particles", 1.0)

	// Associate with passages:
	// doc1: Aristotle and Plato
	g.LinkEntityPassage("Aristotle", "doc1", 1.0)
	g.LinkEntityPassage("Plato", "doc1", 1.0)

	// doc2: Plato and Academy
	g.LinkEntityPassage("Plato", "doc2", 1.0)
	g.LinkEntityPassage("Academy", "doc2", 1.0)

	// doc3: Academy and Athens
	g.LinkEntityPassage("Academy", "doc3", 1.0)
	g.LinkEntityPassage("Athens", "doc3", 1.0)

	// doc4: Quantum and Particles
	g.LinkEntityPassage("Quantum", "doc4", 1.0)
	g.LinkEntityPassage("Particles", "doc4", 1.0)

	// Query seed: Aristotle
	seeds := map[string]float64{
		"Aristotle": 1.0,
	}

	opts := DefaultOptions()
	res := g.ComputePersonalizedPageRank(seeds, opts)

	if !res.Converged {
		t.Fatalf("PPR failed to converge")
	}

	scoreAristotle := res.RawNodeScores["aristotle"]
	scorePlato := res.RawNodeScores["plato"]
	scoreAcademy := res.RawNodeScores["academy"]
	scoreAthens := res.RawNodeScores["athens"]
	scoreQuantum := res.RawNodeScores["quantum"]

	// Score properties:
	// Plato is connected to Aristotle and Academy, so it receives strong activation.
	// Aristotle, Plato, Academy, Athens all receive high scores; Quantum receives 0.
	if !(scorePlato > scoreAcademy && scoreAcademy > scoreAthens && scoreAthens > scoreQuantum) {
		t.Errorf("Expected score gradient Plato(%f) > Academy(%f) > Athens(%f) > Quantum(%f)",
			scorePlato, scoreAcademy, scoreAthens, scoreQuantum)
	}

	if !(scoreAristotle > scoreAthens) {
		t.Errorf("Expected Aristotle(%f) > Athens(%f)", scoreAristotle, scoreAthens)
	}

	if scoreQuantum > 1e-6 {
		t.Errorf("Expected disconnected node Quantum to have near 0 score, got %f", scoreQuantum)
	}

	// Verify passage ranking:
	// doc1, doc2, doc3 should all be ranked higher than doc4
	if len(res.PassageScores) != 4 {
		t.Fatalf("Expected 4 scored passages, got %d", len(res.PassageScores))
	}

	topPassages := make([]string, len(res.PassageScores))
	for i, p := range res.PassageScores {
		topPassages[i] = p.PassageID
	}

	// doc4 must be last
	if topPassages[3] != "doc4" {
		t.Errorf("Expected doc4 to be ranked last, got %v", topPassages)
	}

	// Test explanation path: Aristotle to Athens
	path := g.FindShortestPath("Aristotle", "Athens", 5)
	expectedPath := []string{"aristotle", "plato", "academy", "athens"}
	if len(path) != len(expectedPath) {
		t.Fatalf("Expected path length %d, got %v", len(expectedPath), path)
	}
	for i, step := range expectedPath {
		if path[i] != step {
			t.Errorf("Path step %d mismatch: expected %s, got %s", i, step, path[i])
		}
	}
}
