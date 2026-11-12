package tools

import (
	"encoding/json"
	"sync"

	"google.golang.org/adk/v2/tool"

	"github.com/innomon/agentic/pkg/ahp/protocol"
)

// ServerRegistry catalogs server-side ADK tools exposed over AHP.
type ServerRegistry struct {
	mu    sync.RWMutex
	tools map[string]tool.Tool
	defs  map[string]protocol.ToolDefinition
}

// NewServerRegistry returns a new ServerRegistry.
func NewServerRegistry() *ServerRegistry {
	return &ServerRegistry{
		tools: make(map[string]tool.Tool),
		defs:  make(map[string]protocol.ToolDefinition),
	}
}

// Register registers a server tool with its metadata.
func (r *ServerRegistry) Register(t tool.Tool, requiresApproval bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := t.Name()
	desc := t.Description()

	def := protocol.ToolDefinition{
		Name:             name,
		Description:      desc,
		Parameters:       json.RawMessage(`{"type":"object"}`),
		RequiresApproval: requiresApproval,
	}

	r.tools[name] = t
	r.defs[name] = def
}

// ListDefinitions returns definitions for all registered server tools.
func (r *ServerRegistry) ListDefinitions() []protocol.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	defs := make([]protocol.ToolDefinition, 0, len(r.defs))
	for _, def := range r.defs {
		defs = append(defs, def)
	}
	return defs
}

// GetTool retrieves a tool by name.
func (r *ServerRegistry) GetTool(name string) (tool.Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	t, ok := r.tools[name]
	return t, ok
}
