package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadExampleConfigs(t *testing.T) {
	configs := []string{
		"../../config/config.yaml",
		"../../examples/vscode-ahp/config.yaml",
		"../../examples/a2ui-workflow/config.yaml",
		"../../examples/graph-workflow/config.yaml",
		"../../examples/always-on-memory-agent/config.yaml",
	}

	for _, relPath := range configs {
		cfg, err := Load(relPath)
		if err != nil {
			t.Fatalf("Load(%q) failed: %v", relPath, err)
		}
		if cfg == nil {
			t.Fatalf("Load(%q) returned nil config", relPath)
		}
		if cfg.RootAgent == "" {
			t.Errorf("Load(%q): expected RootAgent to be set", relPath)
		}
		// Ensure BasePath is relative and does not contain absolute path references in workflow edges
		if strings.HasPrefix(cfg.RootAgent, "/") || filepath.IsAbs(cfg.RootAgent) {
			t.Errorf("Load(%q): RootAgent %q must not be an absolute path", relPath, cfg.RootAgent)
		}
	}
}
