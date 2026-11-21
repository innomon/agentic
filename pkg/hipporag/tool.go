package hipporag

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/innomon/agentic/pkg/hipporag/store"
	"github.com/innomon/agentic/pkg/registry"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

// ToolConfig holds configuration for the HippoRAG agent tool.
type ToolConfig struct {
	registry.ToolBase `yaml:",inline"`
	DBPath            string   `yaml:"db_path"`
	EnableWAL         bool     `yaml:"enable_wal"`
	SwarmTopic        string   `yaml:"swarm_topic"`
	SwarmPort         int      `yaml:"swarm_port"`
	Bootstrap         []string `yaml:"bootstrap"`
	SynonymyThreshold float64  `yaml:"synonymy_threshold"`
	DampingFactor     float64  `yaml:"damping_factor"`
	TopK              int      `yaml:"top_k"`
}

var (
	engineRegistryMu sync.Mutex
	engineRegistry   = make(map[string]*Engine)
)

// getOrCreateSharedEngine manages shared engines keyed by DBPath / SwarmTopic.
func getOrCreateSharedEngine(cfg *ToolConfig) (*Engine, error) {
	engineRegistryMu.Lock()
	defer engineRegistryMu.Unlock()

	key := cfg.DBPath
	if key == "" {
		key = ":memory:"
	}
	if cfg.SwarmTopic != "" {
		key += ":" + cfg.SwarmTopic
	}

	if eng, ok := engineRegistry[key]; ok {
		return eng, nil
	}

	engineCfg := DefaultConfig()
	engineCfg.StoreOptions = store.StoreOptions{
		DBPath:     cfg.DBPath,
		EnableWAL:  cfg.EnableWAL,
		SwarmTopic: cfg.SwarmTopic,
		SwarmPort:  cfg.SwarmPort,
		Bootstrap:  cfg.Bootstrap,
	}
	if cfg.SynonymyThreshold > 0 {
		engineCfg.SynonymyThreshold = cfg.SynonymyThreshold
	}
	if cfg.DampingFactor > 0 {
		engineCfg.DampingFactor = cfg.DampingFactor
	}
	if cfg.TopK > 0 {
		engineCfg.TopK = cfg.TopK
	}

	eng, err := NewEngine(engineCfg)
	if err != nil {
		return nil, err
	}

	engineRegistry[key] = eng
	return eng, nil
}

func hipporagToolCreator(_ context.Context, name string, cfg *ToolConfig, _ registry.SandboxRegistry) (tool.Tool, error) {
	eng, err := getOrCreateSharedEngine(cfg)
	if err != nil {
		return nil, fmt.Errorf("hipporag tool %q: %w", name, err)
	}

	desc := cfg.Description
	if desc == "" {
		desc = "Associative memory and multi-hop knowledge retrieval tool powered by HippoRAG and sqlite-p2p."
	}

	return functiontool.New(functiontool.Config{
		Name:        name,
		Description: desc,
	}, func(ctx agent.Context, args map[string]any) (any, error) {
		action, _ := args["action"].(string)
		action = strings.ToLower(strings.TrimSpace(action))

		// If content is provided or action is "index", perform indexing
		if action == "index" || args["content"] != nil {
			content, _ := args["content"].(string)
			content = strings.TrimSpace(content)
			if content == "" {
				return map[string]any{"error": "content parameter is required for index action"}, nil
			}

			id, _ := args["id"].(string)
			if id == "" {
				id = uuid.New().String()
			}

			var metadata map[string]any
			if m, ok := args["metadata"].(map[string]any); ok {
				metadata = m
			}

			if err := eng.IndexDocument(ctx, id, content, metadata); err != nil {
				return map[string]any{"error": fmt.Sprintf("indexing failed: %v", err)}, nil
			}

			return map[string]any{
				"success": true,
				"id":      id,
				"message": "Document successfully indexed into hippocampal memory graph",
			}, nil
		}

		// Otherwise default to associative query
		query, _ := args["query"].(string)
		query = strings.TrimSpace(query)
		if query == "" {
			return map[string]any{"error": "query parameter is required"}, nil
		}

		topK := 5
		if kVal, ok := args["top_k"].(float64); ok && kVal > 0 {
			topK = int(kVal)
		} else if kVal, ok := args["top_k"].(int); ok && kVal > 0 {
			topK = kVal
		}

		result, err := eng.Query(ctx, query, topK)
		if err != nil {
			return map[string]any{"error": fmt.Sprintf("query failed: %v", err)}, nil
		}

		return result, nil
	})
}

func init() {
	registry.RegisterToolType("hipporag", hipporagToolCreator)
}
