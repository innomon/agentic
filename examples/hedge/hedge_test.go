package hedge_test

import (
	"testing"

	"github.com/innomon/agentic/pkg/config"
	"github.com/innomon/agentic/pkg/registry"
)

func TestHedge_ConfigValidation(t *testing.T) {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		t.Fatalf("Failed to load config.yaml: %v", err)
	}

	if cfg.RootAgent != "master_trader" {
		t.Errorf("Expected root_agent 'master_trader', got '%s'", cfg.RootAgent)
	}

	expectedAgents := []string{
		"master_trader",
		"technical_analyst",
		"fundamental_analyst",
		"sentiment_analyst",
		"risk_manager",
	}

	for _, name := range expectedAgents {
		agentCfg, err := cfg.GetAgent(name)
		if err != nil {
			t.Errorf("Missing expected agent %q: %v", name, err)
			continue
		}
		if agentCfg == nil {
			t.Errorf("Agent %q is nil", name)
		}
	}

	// Verify master_trader sub-agents
	masterEntry, err := cfg.GetAgent("master_trader")
	if err != nil {
		t.Fatalf("Failed to get master_trader: %v", err)
	}
	llmCfg, ok := masterEntry.Config.(*registry.LLMAgentConfig)
	if !ok {
		t.Fatalf("Expected master_trader to be LLMAgentConfig, got %T", masterEntry.Config)
	}
	_ = llmCfg

	expectedSubAgents := []string{
		"technical_analyst",
		"fundamental_analyst",
		"sentiment_analyst",
		"risk_manager",
	}

	subMap := make(map[string]bool)
	for _, sub := range masterEntry.SubAgents {
		subMap[sub] = true
	}

	for _, expectedSub := range expectedSubAgents {
		if !subMap[expectedSub] {
			t.Errorf("master_trader missing expected sub-agent %q", expectedSub)
		}
	}

	// Verify specialist agents have MCP toolset configured
	specialists := []string{
		"technical_analyst",
		"fundamental_analyst",
		"sentiment_analyst",
		"risk_manager",
	}

	for _, spec := range specialists {
		specEntry, err := cfg.GetAgent(spec)
		if err != nil {
			t.Errorf("Failed to get %s: %v", spec, err)
			continue
		}
		specLLM, ok := specEntry.Config.(*registry.LLMAgentConfig)
		if !ok {
			t.Errorf("Expected %s to be LLMAgentConfig, got %T", spec, specEntry.Config)
			continue
		}
		if len(specLLM.MCPToolsets) == 0 {
			t.Errorf("Expected %s to have at least 1 MCPToolset", spec)
		}
	}
}
