package bridge

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/runner"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
	"github.com/innomon/agentic/pkg/ahp/tools"
)

const ahpAppName = "Agentic"

// AgentBridge bridges AHP session requests to an ADK runner and streams back events.
type AgentBridge struct {
	runner         *runner.Runner
	rootAgent      agent.Agent
	sessionService adksession.Service
	sessionMgr     *session.Manager
	serverTools    *tools.ServerRegistry

	mu sync.RWMutex
}

// Config defines options for creating an AgentBridge.
type Config struct {
	LauncherConfig *launcher.Config
	SessionManager *session.Manager
	ServerTools    *tools.ServerRegistry
}

// New creates a new AgentBridge.
func New(cfg Config) (*AgentBridge, error) {
	if cfg.LauncherConfig == nil {
		return nil, fmt.Errorf("launcher config is required")
	}

	sessionSvc := cfg.LauncherConfig.SessionService
	if sessionSvc == nil {
		sessionSvc = adksession.InMemoryService()
	}

	rootAgent := cfg.LauncherConfig.AgentLoader.RootAgent()

	r, err := runner.New(runner.Config{
		AppName:         ahpAppName,
		Agent:           rootAgent,
		SessionService:  sessionSvc,
		ArtifactService: cfg.LauncherConfig.ArtifactService,
		MemoryService:   cfg.LauncherConfig.MemoryService,
	})
	if err != nil {
		return nil, fmt.Errorf("creating adk runner: %w", err)
	}

	sessionMgr := cfg.SessionManager
	if sessionMgr == nil {
		sessionMgr = session.NewManager()
	}

	serverTools := cfg.ServerTools
	if serverTools == nil {
		serverTools = tools.NewServerRegistry()
	}

	return &AgentBridge{
		runner:         r,
		rootAgent:      rootAgent,
		sessionService: sessionSvc,
		sessionMgr:     sessionMgr,
		serverTools:    serverTools,
	}, nil
}

// Runner returns the underlying ADK runner.
func (ab *AgentBridge) Runner() *runner.Runner {
	return ab.runner
}

// SessionManager returns the AHP session manager.
func (ab *AgentBridge) SessionManager() *session.Manager {
	return ab.sessionMgr
}

// ServerTools returns the server tool catalog.
func (ab *AgentBridge) ServerTools() *tools.ServerRegistry {
	return ab.serverTools
}

// HandlePrompt processes a prompt from a client, streaming events and updates through the session.
func (ab *AgentBridge) HandlePrompt(ctx context.Context, sess *session.Session, reqID string, params *protocol.SessionSendParams) (string, error) {
	userID := params.UserID
	if userID == "" {
		userID = sess.UserID()
	}
	if userID == "" {
		userID = "anonymous"
	}

	// 1. Record user turn
	userTurnID := fmt.Sprintf("turn-%d-user", time.Now().UnixNano())
	sess.AddTurn(protocol.MessageTurn{
		TurnID:    userTurnID,
		Role:      "user",
		Text:      params.Text,
		Status:    "completed",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})

	// 2. Prepare assistant turn
	asstTurnID := fmt.Sprintf("turn-%d-asst", time.Now().UnixNano())
	sess.AddTurn(protocol.MessageTurn{
		TurnID:    asstTurnID,
		Role:      "assistant",
		Text:      "",
		Status:    "streaming",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})

	sess.SetStatus("busy")

	// 3. Register client-contributed tools if any
	if len(params.ClientTools) > 0 {
		proxy := tools.NewClientToolProxy(sess, tools.DefaultClientToolTimeout)
		_, err := proxy.BuildTools(params.ClientTools)
		if err != nil {
			log.Printf("ahp bridge: warning registering client tools: %v", err)
		}
	}

	// 4. Ensure ADK session exists in sessionService
	_, err := ab.sessionService.Get(ctx, &adksession.GetRequest{
		AppName:   ahpAppName,
		UserID:    userID,
		SessionID: sess.ID(),
	})
	if err != nil {
		_, _ = ab.sessionService.Create(ctx, &adksession.CreateRequest{
			AppName:   ahpAppName,
			UserID:    userID,
			SessionID: sess.ID(),
		})
	}

	userMsg := genai.NewContentFromText(params.Text, genai.RoleUser)

	var finalText string
	for event, err := range ab.runner.Run(ctx, userID, sess.ID(), userMsg, agent.RunConfig{
		StreamingMode: agent.StreamingModeSSE,
	}) {
		if err != nil {
			sess.SetStatus("error")
			errMsg := fmt.Sprintf("agent execution error: %v", err)
			errNotif, _ := protocol.NewNotification("agent.error", map[string]any{
				"sessionId": sess.ID(),
				"turnId":    asstTurnID,
				"error":     errMsg,
			})
			sess.Broadcast(errNotif)
			return "", err
		}

		if event.Content == nil {
			continue
		}

		for _, p := range event.Content.Parts {
			if p.Thought && p.Text != "" {
				sess.AppendDelta(asstTurnID, "thought", p.Text)
			} else if p.Text != "" {
				sess.AppendDelta(asstTurnID, "text", p.Text)
				finalText += p.Text
			}
		}
	}

	sess.SetStatus("idle")

	// Emit final completion notification
	finalNotif, _ := protocol.NewNotification("agent.chunk", protocol.EventStreamChunk{
		SessionID: sess.ID(),
		TurnID:    asstTurnID,
		Delta:     "",
		IsFinal:   true,
	})
	sess.Broadcast(finalNotif)

	return finalText, nil
}
