package gnogent

import (
	"context"
	"database/sql"
	"fmt"
	"iter"
	"os"

	"github.com/innomon/agentic/pkg/gnogent/storage"
	"github.com/innomon/agentic/pkg/gnovm"
	"github.com/innomon/agentic/pkg/registry"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

type GnoAgentConfig struct {
	registry.AgentBase `yaml:",inline"`
	Database           struct {
		DSN         string   `yaml:"dsn"`
		DBPath      string   `yaml:"db_path"`
		EnableWAL   bool     `yaml:"enable_wal"`
		SwarmTopic  string   `yaml:"swarm_topic"`
		SwarmPort   int      `yaml:"swarm_port"`
		Bootstrap   []string `yaml:"bootstrap"`
		AutoMigrate bool     `yaml:"auto_migrate"`
	} `yaml:"database"`
	GnoVM struct {
		SourceFile string `yaml:"source_file"`
		PkgPath    string `yaml:"pkg_path"`
	} `yaml:"gnovm"`
	Tools []string `yaml:"tools"`
}

func (c *GnoAgentConfig) Validate() error {
	if c.Database.DBPath == "" && c.Database.DSN == "" {
		return fmt.Errorf("database.db_path or database.dsn is required for gnoagent")
	}
	if c.GnoVM.SourceFile == "" {
		return fmt.Errorf("gnovm.source_file is required for gnoagent")
	}
	return nil
}

func gnoAgentCreator(ctx context.Context, name string, cfg *GnoAgentConfig, _ registry.ModelRegistry, tools registry.ToolRegistry, sub []agent.Agent) (agent.Agent, error) {
	engine, err := storage.OpenP2PEngine(storage.Options{
		DBPath:     cfg.Database.DBPath,
		DSN:        cfg.Database.DSN,
		EnableWAL:  cfg.Database.EnableWAL,
		SwarmTopic: cfg.Database.SwarmTopic,
		SwarmPort:  cfg.Database.SwarmPort,
		Bootstrap:  cfg.Database.Bootstrap,
	})
	if err != nil {
		return nil, fmt.Errorf("gnoagent %q: sqlite-p2p connection failed: %w", name, err)
	}
	db := engine.DB()
	if err := storage.EnsureAgentSessionsTable(db); err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("gnoagent %q: migration failed: %w", name, err)
	}

	pkgPath := cfg.GnoVM.PkgPath
	if pkgPath == "" {
		pkgPath = "gno.land/p/agent"
	}

	gnoSource, err := os.ReadFile(cfg.GnoVM.SourceFile)
	if err != nil {
		return nil, fmt.Errorf("gnoagent %q: gno source file not found: %w", name, err)
	}

	vmWrapper, err := gnovm.NewAgentWrapper(pkgPath, string(gnoSource), nil)
	if err != nil {
		return nil, fmt.Errorf("gnoagent %q: GnoVM failed to boot: %w", name, err)
	}

	var toolList []tool.Tool
	if len(cfg.Tools) > 0 && tools != nil {
		toolList, err = tools.GetMultiple(ctx, cfg.Tools)
		if err != nil {
			return nil, fmt.Errorf("gnoagent %q: failed to get tools: %w", name, err)
		}
	}

	return agent.New(agent.Config{
		Name:        name,
		Description: cfg.Description,
		SubAgents:   sub,
		Run:         newGnoRun(db, vmWrapper, sub, toolList),
	})
}

func extractUserText(content *genai.Content) string {
	if content == nil {
		return ""
	}
	for _, part := range content.Parts {
		if part.Text != "" {
			return part.Text
		}
	}
	return ""
}

func newGnoRun(db *sql.DB, vm *gnovm.AgentWrapper, sub []agent.Agent, tools []tool.Tool) func(agent.InvocationContext) iter.Seq2[*session.Event, error] {
	return func(invCtx agent.InvocationContext) iter.Seq2[*session.Event, error] {
		return func(yield func(*session.Event, error) bool) {
			userInput := extractUserText(invCtx.UserContent())
			if userInput == "" {
				yield(nil, fmt.Errorf("gnoagent: empty user input"))
				return
			}

			userID := invCtx.Session().UserID()
			vm.Machine.Context = &gnovm.AgentContext{
				InvCtx:    invCtx,
				SubAgents: sub,
				Tools:     tools,
			}

			// 1. Thaw: Restore GnoVM state from DB
			var vmState []byte
			if err := db.QueryRow(`SELECT vm_state FROM agent_sessions WHERE user_id = ? ORDER BY id DESC LIMIT 1`, userID).Scan(&vmState); err == nil && len(vmState) > 0 {
				if err := vm.RestoreState(vmState); err != nil {
					yield(nil, fmt.Errorf("gnoagent: thaw failure: %w", err))
					return
				}
			}

			// 2. Pulse: Set input variable and run main()
			if err := vm.SetInput(userInput); err != nil {
				yield(nil, fmt.Errorf("gnoagent: failed to set input: %w", err))
				return
			}

			if err := vm.Run(); err != nil {
				yield(nil, fmt.Errorf("gnoagent: execution error: %w", err))
				return
			}

			// 3. Prompt: Get output variable from GnoVM
			response, err := vm.GetOutput()
			if err != nil {
				yield(nil, fmt.Errorf("gnoagent: failed to get output: %w", err))
				return
			}

			// 4. Freeze: Persist GnoVM state to DB
			blob, err := vm.ExportState()
			if err != nil {
				yield(nil, fmt.Errorf("gnoagent: freeze failure: %w", err))
				return
			}

			var existingID uint
			if err := db.QueryRow(`SELECT id FROM agent_sessions WHERE user_id = ? LIMIT 1`, userID).Scan(&existingID); err == nil && existingID > 0 {
				_, _ = db.Exec(`UPDATE agent_sessions SET vm_state = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, blob, existingID)
			} else {
				_, _ = db.Exec(`INSERT INTO agent_sessions (user_id, vm_state) VALUES (?, ?)`, userID, blob)
			}

			event := session.NewEvent(invCtx, invCtx.InvocationID())
			event.LLMResponse = model.LLMResponse{
				Content: genai.NewContentFromText(response, genai.RoleModel),
			}
			yield(event, nil)
		}
	}
}

func init() {
	registry.RegisterAgentType("gnogent", gnoAgentCreator)
}
