package stdio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
)

// Runner manages a local stdio JSON-RPC 2.0 connection.
type Runner struct {
	bridge     *bridge.AgentBridge
	reader     *protocol.StdioReader
	writer     *protocol.StdioWriter
	writeMu    sync.Mutex
	eventCh    chan *protocol.Request
	activeSess *session.Session
	sessMu     sync.Mutex
	clientID   string
	userID     string
}

// NewRunner creates a new Stdio Runner.
func NewRunner(b *bridge.AgentBridge, r io.Reader, w io.Writer) *Runner {
	return &Runner{
		bridge:   b,
		reader:   protocol.NewStdioReader(r),
		writer:   protocol.NewStdioWriter(w),
		eventCh:  make(chan *protocol.Request, 100),
		clientID: "stdio-client",
		userID:   "stdio-user",
	}
}

// Run listens for requests on stdin and dispatches them until EOF or context cancellation.
func (sr *Runner) Run(ctx context.Context) error {
	// Start event consumer that writes notifications to stdout
	eventDone := make(chan struct{})
	go func() {
		defer close(eventDone)
		for {
			select {
			case <-ctx.Done():
				return
			case req, ok := <-sr.eventCh:
				if !ok {
					return
				}
				sr.sendFrame(req)
			}
		}
	}()

	defer func() {
		sr.sessMu.Lock()
		if sr.activeSess != nil {
			sr.activeSess.DetachClient(sr.clientID)
			sr.activeSess = nil
		}
		sr.sessMu.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		req, err := sr.reader.ReadRequest()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("read stdio request: %w", err)
		}

		sr.dispatch(ctx, req)
	}
}

func (sr *Runner) sendFrame(v any) {
	sr.writeMu.Lock()
	defer sr.writeMu.Unlock()
	_ = sr.writer.WriteFrame(v)
}

func (sr *Runner) dispatch(ctx context.Context, req *protocol.Request) {
	switch req.Method {
	case "initialize":
		var serverTools []string
		if sr.bridge.ServerTools() != nil {
			for _, def := range sr.bridge.ServerTools().ListDefinitions() {
				serverTools = append(serverTools, def.Name)
			}
		}

		res := protocol.NewResponse(req.ID, protocol.InitializeResult{
			ProtocolVersion: "1.0",
			HostInfo: protocol.HostInfo{
				Name:    "Agentic Stdio Host",
				Version: "1.0.0",
			},
			Capabilities: protocol.HostCapabilities{
				MultiClient:         true,
				SessionPersistence:  true,
				Streaming:           true,
				ClientTools:         true,
				ServerTools:         serverTools,
				SupportedTransports: []string{"stdio"},
			},
		})
		sr.sendFrame(res)

	case "initialized":
		// Notification ACK

	case "session.create":
		var params protocol.SessionCreateParams
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}

		sess, err := sr.bridge.SessionManager().CreateSession(params.SessionID, sr.userID, params.Title, params.Metadata)
		if err != nil {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeSessionAlreadyExists, err.Error(), nil))
			return
		}

		sr.sessMu.Lock()
		if sr.activeSess != nil {
			sr.activeSess.DetachClient(sr.clientID)
		}
		sr.activeSess = sess
		sess.AttachClient(sr.clientID, sr.eventCh)
		sr.sessMu.Unlock()

		res := protocol.NewResponse(req.ID, protocol.SessionCreateResult{
			SessionID: sess.ID(),
			Title:     sess.Title(),
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
			State:     sess.Snapshot(),
		})
		sr.sendFrame(res)

	case "session.attach":
		var params protocol.SessionAttachParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.SessionID == "" {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "sessionId required", nil))
			return
		}

		sess, err := sr.bridge.SessionManager().GetSession(params.SessionID)
		if err != nil {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, err.Error(), nil))
			return
		}

		sr.sessMu.Lock()
		if sr.activeSess != nil {
			sr.activeSess.DetachClient(sr.clientID)
		}
		sr.activeSess = sess
		sess.AttachClient(sr.clientID, sr.eventCh)
		sr.sessMu.Unlock()

		res := protocol.NewResponse(req.ID, protocol.SessionAttachResult{
			SessionID: sess.ID(),
			State:     sess.Snapshot(),
		})
		sr.sendFrame(res)

	case "session.list":
		summaries := sr.bridge.SessionManager().ListSessions()
		sr.sendFrame(protocol.NewResponse(req.ID, protocol.SessionListResult{
			Sessions: summaries,
		}))

	case "session.send":
		var params protocol.SessionSendParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Text == "" {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "text is required", nil))
			return
		}

		sr.sessMu.Lock()
		sess := sr.activeSess
		sr.sessMu.Unlock()

		if sess == nil {
			// Auto-create session if none active
			sess = sr.bridge.SessionManager().GetOrCreateSession("", sr.userID, "Stdio Session", nil)
			sr.sessMu.Lock()
			sr.activeSess = sess
			sess.AttachClient(sr.clientID, sr.eventCh)
			sr.sessMu.Unlock()
		}

		sr.sendFrame(protocol.NewResponse(req.ID, map[string]string{"status": "accepted"}))

		go func() {
			_, err := sr.bridge.HandlePrompt(ctx, sess, fmt.Sprintf("%v", req.ID), &params)
			if err != nil {
				sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeInternalError, err.Error(), nil))
			}
		}()

	case "tool.approve":
		var params protocol.ToolApproveParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.CallID == "" {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "callId is required", nil))
			return
		}

		sr.sessMu.Lock()
		sess := sr.activeSess
		sr.sessMu.Unlock()

		if sess == nil {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "no active session", nil))
			return
		}

		ok := sess.ResolveApproval(params.CallID, params.Approved, params.Reason)
		if !ok {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeToolNotFound, "approval not found", nil))
			return
		}

		sr.sendFrame(protocol.NewResponse(req.ID, map[string]string{"status": "resolved"}))

	case "tool.clientResult":
		var params protocol.ToolClientResultParams
		if err := json.Unmarshal(req.Params, &params); err != nil || params.CallID == "" {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "callId is required", nil))
			return
		}

		sr.sessMu.Lock()
		sess := sr.activeSess
		sr.sessMu.Unlock()

		if sess == nil {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "no active session", nil))
			return
		}

		ok := sess.ResolveClientTool(&params)
		if !ok {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeToolNotFound, "pending client tool not found", nil))
			return
		}

		sr.sendFrame(protocol.NewResponse(req.ID, map[string]string{"status": "received"}))

	default:
		if !req.IsNotification() {
			sr.sendFrame(protocol.NewErrorResponse(req.ID, protocol.CodeMethodNotFound, "method not found: "+req.Method, nil))
		}
	}
}
