package wasm

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWasmSearchTool(t *testing.T) {
	wasmPath := filepath.Join("..", "..", "examples", "search", "wasm-search", "search.wasm")
	wasmBytes, err := os.ReadFile(wasmPath)
	if err != nil {
		t.Skipf("search.wasm not found (%v); run make -C examples/search/wasm-search", err)
	}

	policy := &SecurityPolicy{
		MemoryMaxPages: 512,
	}

	// Empty query should be rejected by search.js without network access.
	res, err := executeWasmTool(context.Background(), wasmBytes, policy, "web_search", map[string]any{
		"query": "",
	})
	if err != nil {
		t.Fatalf("executeWasmTool(empty query) failed: %v", err)
	}
	resMap, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T: %#v", res, res)
	}
	if resMap["error"] != "missing required 'query' parameter" {
		t.Fatalf("unexpected error field: %#v", resMap)
	}

	// Non-empty query with empty AllowedDomains should hit http_fetch and report domain denial.
	res, err = executeWasmTool(context.Background(), wasmBytes, policy, "web_search", map[string]any{
		"query": "golang",
	})
	if err != nil {
		t.Fatalf("executeWasmTool(denied domain) failed: %v", err)
	}
	resMap, ok = res.(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T: %#v", res, res)
	}
	errs, ok := resMap["errors"].([]any)
	if !ok || len(errs) == 0 {
		t.Fatalf("expected errors from denied http_fetch, got %#v", resMap)
	}
}
