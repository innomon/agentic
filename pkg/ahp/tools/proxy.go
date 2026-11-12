package tools

import (
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
)

// DefaultClientToolTimeout is the maximum time to wait for a client to respond with tool output.
var DefaultClientToolTimeout = 30 * time.Second

// ClientToolProxy converts client-contributed tools into ADK-compatible tools.
type ClientToolProxy struct {
	session *session.Session
	timeout time.Duration
}

// NewClientToolProxy creates a new ClientToolProxy for a session.
func NewClientToolProxy(sess *session.Session, timeout time.Duration) *ClientToolProxy {
	if timeout <= 0 {
		timeout = DefaultClientToolTimeout
	}
	return &ClientToolProxy{
		session: sess,
		timeout: timeout,
	}
}

// BuildTool wraps a protocol.ToolDefinition into an ADK tool.Tool.
func (p *ClientToolProxy) BuildTool(def protocol.ToolDefinition) (tool.Tool, error) {
	return functiontool.New(functiontool.Config{
		Name:        def.Name,
		Description: def.Description,
	}, func(ctx agent.Context, args map[string]any) (any, error) {
		callID := fmt.Sprintf("call-%d", time.Now().UnixNano())

		argsBytes, err := json.Marshal(args)
		if err != nil {
			argsBytes = []byte("{}")
		}

		// Check if interactive approval is required
		if def.RequiresApproval {
			pa := p.session.RegisterPendingApproval(callID, def.Name, argsBytes, true)
			p.session.SetStatus("waiting_approval")

			notif, _ := protocol.NewNotification("tool.call", protocol.EventToolCall{
				SessionID:         p.session.ID(),
				CallID:            callID,
				ToolName:          def.Name,
				Arguments:         argsBytes,
				NeedsApproval:     true,
				ClientContributed: true,
			})
			p.session.Broadcast(notif)

			// Wait for approval
			select {
			case approved := <-pa.ResponseCh:
				if !approved {
					p.session.SetStatus("busy")
					return nil, fmt.Errorf("tool execution %q rejected by user: %s", def.Name, pa.Reason)
				}
			case <-ctx.Done():
				p.session.SetStatus("busy")
				return nil, ctx.Err()
			case <-time.After(p.timeout):
				p.session.SetStatus("busy")
				return nil, fmt.Errorf("tool approval timed out after %v", p.timeout)
			}
		}

		p.session.SetStatus("running_tool")

		// Register for client execution result
		resCh := p.session.RegisterPendingClientTool(callID)

		// Broadcast invocation event to client
		invokeNotif, _ := protocol.NewNotification("tool.call", protocol.EventToolCall{
			SessionID:         p.session.ID(),
			CallID:            callID,
			ToolName:          def.Name,
			Arguments:         argsBytes,
			NeedsApproval:     false,
			ClientContributed: true,
		})
		p.session.Broadcast(invokeNotif)

		// Await result from client
		select {
		case res := <-resCh:
			p.session.SetStatus("busy")
			if res.Error != "" {
				resNotif, _ := protocol.NewNotification("tool.result", protocol.EventToolResult{
					SessionID: p.session.ID(),
					CallID:    callID,
					ToolName:  def.Name,
					Error:     res.Error,
				})
				p.session.Broadcast(resNotif)
				return nil, fmt.Errorf("client tool error: %s", res.Error)
			}

			resNotif, _ := protocol.NewNotification("tool.result", protocol.EventToolResult{
				SessionID: p.session.ID(),
				CallID:    callID,
				ToolName:  def.Name,
				Result:    res.Result,
			})
			p.session.Broadcast(resNotif)
			return res.Result, nil

		case <-ctx.Done():
			p.session.SetStatus("busy")
			return nil, ctx.Err()

		case <-time.After(p.timeout):
			p.session.SetStatus("busy")
			return nil, fmt.Errorf("client tool execution %q timed out after %v", def.Name, p.timeout)
		}
	})
}

// BuildTools builds multiple ADK tools from client tool definitions.
func (p *ClientToolProxy) BuildTools(defs []protocol.ToolDefinition) ([]tool.Tool, error) {
	var tools []tool.Tool
	for _, def := range defs {
		t, err := p.BuildTool(def)
		if err != nil {
			return nil, fmt.Errorf("building client tool %q: %w", def.Name, err)
		}
		tools = append(tools, t)
	}
	return tools, nil
}
