package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/innomon/agentic/pkg/config"
	"github.com/innomon/agentic/pkg/registry"
)

const testConfigYAML = `
models:
  fake-model:
    provider: gemini
    model_id: gemini-2.5-flash

tools:
  test_write:
    type: workspace
    op: write_file
    workspace_root: ./test_data/workspaces

  test_read:
    type: workspace
    op: read_file
    workspace_root: ./test_data/workspaces

  test_list:
    type: workspace
    op: list_files
    workspace_root: ./test_data/workspaces

  test_shell:
    type: workspace
    op: run_shell
    workspace_root: ./test_data/workspaces

  test_reset:
    type: workspace
    op: reset_workspace
    workspace_root: ./test_data/workspaces

agents:
  TestAgent:
    model: fake-model
    tools: [test_write, test_read, test_list, test_shell, test_reset]
`

func TestWorkspaceToolRegistry(t *testing.T) {
	tempDir := t.TempDir()
	cfgPath := filepath.Join(tempDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(testConfigYAML), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	reg := registry.New(cfg)
	defer reg.Close()

	ctx := context.Background()

	// Verify all 5 tools can be instantiated
	toolNames := []string{"test_write", "test_read", "test_list", "test_shell", "test_reset"}
	tools, err := reg.GetTools(ctx, toolNames)
	if err != nil {
		t.Fatalf("GetTools failed: %v", err)
	}
	if len(tools) != 5 {
		t.Fatalf("Expected 5 tools, got %d", len(tools))
	}

	for i, toolName := range toolNames {
		if tools[i].Name() != toolName {
			t.Errorf("Tool %d name = %q, want %q", i, tools[i].Name(), toolName)
		}
	}

	_ = tempDir
}
