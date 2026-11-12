package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)

// ClientConn manages a connected WebSocket client speaking AHP.
type ClientConn struct {
	server    *Server
	ws        *websocket.Conn
	clientID  string
	userID    string
	bridge    *bridge.AgentBridge
	eventCh   chan *protocol.Request
	closeOnce sync.Once
	ctx       context.Context
	cancel    context.CancelFunc

	mu          sync.Mutex
	activeSess  *session.Session
	writeMu     sync.Mutex
	initialized bool
}

// NewClientConn creates a new client connection.
func NewClientConn(s *Server, ws *websocket.Conn, clientID, userID string) *ClientConn {
	ctx, cancel := context.WithCancel(context.Background())
	return &ClientConn{
		server:   s,
		ws:       ws,
		clientID: clientID,
		userID:   userID,
		bridge:   s.bridge,
		eventCh:  make(chan *protocol.Request, 100),
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Start begins the read and write pumps.
func (c *ClientConn) Start() {
	go c.writePump()
	c.readPump()
}

// Close closes the connection and cleans up session attachments.
func (c *ClientConn) Close() {
	c.closeOnce.Do(func() {
		c.cancel()

		c.mu.Lock()
		if c.activeSess != nil {
			c.activeSess.DetachClient(c.clientID)
			c.activeSess = nil
		}
		c.mu.Unlock()

		_ = c.ws.Close()
		c.server.removeConn(c)
	})
}

// writePump drains the event channel and ping ticks to write messages.
func (c *ClientConn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Close()
	}()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			c.writeMu.Lock()
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			err := c.ws.WriteMessage(websocket.PingMessage, nil)
			c.writeMu.Unlock()
			if err != nil {
				return
			}
		case req, ok := <-c.eventCh:
			if !ok {
				return
			}
			data, err := protocol.EncodeFrame(req)
			if err != nil {
				continue
			}
			c.writeMu.Lock()
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			err = c.ws.WriteMessage(websocket.TextMessage, data)
			c.writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// SendResponse writes a JSON-RPC response back to the client.
func (c *ClientConn) SendResponse(res *protocol.Response) error {
	data, err := protocol.EncodeFrame(res)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
	return c.ws.WriteMessage(websocket.TextMessage, data)
}

// readPump reads JSON-RPC requests from the client.
func (c *ClientConn) readPump() {
	defer c.Close()

	c.ws.SetReadLimit(10 * 1024 * 1024)
	_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
	c.ws.SetPongHandler(func(string) error {
		_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, msg, err := c.ws.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("ahp: ws read error: %v", err)
			}
			break
		}

		req, err := protocol.DecodeRequest(msg)
		if err != nil {
			res := protocol.NewErrorResponse(nil, protocol.CodeParseError, err.Error(), nil)
			_ = c.SendResponse(res)
			continue
		}

		go c.handleRequest(req)
	}
}

// handleRequest dispatches a single request.
func (c *ClientConn) handleRequest(req *protocol.Request) {
	switch req.Method {
	case "initialize":
		c.handleInitialize(req)
	case "initialized":
		// notification, no response
		c.initialized = true
	case "session.create":
		c.handleSessionCreate(req)
	case "session.attach":
		c.handleSessionAttach(req)
	case "session.detach":
		c.handleSessionDetach(req)
	case "session.list":
		c.handleSessionList(req)
	case "session.delete":
		c.handleSessionDelete(req)
	case "session.send":
		c.handleSessionSend(req)
	case "tool.approve":
		c.handleToolApprove(req)
	case "tool.clientResult":
		c.handleToolClientResult(req)
	default:
		if !req.IsNotification() {
			_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeMethodNotFound, "method not found: "+req.Method, nil))
		}
	}
}

func (c *ClientConn) handleInitialize(req *protocol.Request) {
	var params protocol.InitializeParams
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}

	var serverTools []string
	if c.bridge.ServerTools() != nil {
		for _, def := range c.bridge.ServerTools().ListDefinitions() {
			serverTools = append(serverTools, def.Name)
		}
	}

	res := protocol.NewResponse(req.ID, protocol.InitializeResult{
		ProtocolVersion: "1.0",
		HostInfo: protocol.HostInfo{
			Name:    "Agentic Agent Host",
			Version: "1.0.0",
		},
		Capabilities: protocol.HostCapabilities{
			MultiClient:         true,
			SessionPersistence:  true,
			Streaming:           true,
			ClientTools:         true,
			ServerTools:         serverTools,
			SupportedTransports: []string{"websocket", "stdio", "http"},
		},
	})
	_ = c.SendResponse(res)
}

func (c *ClientConn) handleSessionCreate(req *protocol.Request) {
	var params protocol.SessionCreateParams
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}

	userID := params.UserID
	if userID == "" {
		userID = c.userID
	}

	sess, err := c.bridge.SessionManager().CreateSession(params.SessionID, userID, params.Title, params.Metadata)
	if err != nil {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionAlreadyExists, err.Error(), nil))
		return
	}

	c.mu.Lock()
	if c.activeSess != nil {
		c.activeSess.DetachClient(c.clientID)
	}
	c.activeSess = sess
	sess.AttachClient(c.clientID, c.eventCh)
	c.mu.Unlock()

	res := protocol.NewResponse(req.ID, protocol.SessionCreateResult{
		SessionID: sess.ID(),
		Title:     sess.Title(),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		State:     sess.Snapshot(),
	})
	_ = c.SendResponse(res)
}

func (c *ClientConn) handleSessionAttach(req *protocol.Request) {
	var params protocol.SessionAttachParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.SessionID == "" {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "sessionId is required", nil))
		return
	}

	sess, err := c.bridge.SessionManager().GetSession(params.SessionID)
	if err != nil {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, err.Error(), nil))
		return
	}

	c.mu.Lock()
	if c.activeSess != nil {
		c.activeSess.DetachClient(c.clientID)
	}
	c.activeSess = sess
	sess.AttachClient(c.clientID, c.eventCh)
	c.mu.Unlock()

	res := protocol.NewResponse(req.ID, protocol.SessionAttachResult{
		SessionID: sess.ID(),
		State:     sess.Snapshot(),
	})
	_ = c.SendResponse(res)
}

func (c *ClientConn) handleSessionDetach(req *protocol.Request) {
	var params protocol.SessionDetachParams
	_ = json.Unmarshal(req.Params, &params)

	c.mu.Lock()
	if c.activeSess != nil && (params.SessionID == "" || c.activeSess.ID() == params.SessionID) {
		c.activeSess.DetachClient(c.clientID)
		c.activeSess = nil
	}
	c.mu.Unlock()

	_ = c.SendResponse(protocol.NewResponse(req.ID, map[string]string{"status": "detached"}))
}

func (c *ClientConn) handleSessionList(req *protocol.Request) {
	summaries := c.bridge.SessionManager().ListSessions()
	_ = c.SendResponse(protocol.NewResponse(req.ID, protocol.SessionListResult{
		Sessions: summaries,
	}))
}

func (c *ClientConn) handleSessionDelete(req *protocol.Request) {
	var params protocol.SessionDetachParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.SessionID == "" {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "sessionId is required", nil))
		return
	}

	if err := c.bridge.SessionManager().DeleteSession(params.SessionID); err != nil {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, err.Error(), nil))
		return
	}

	_ = c.SendResponse(protocol.NewResponse(req.ID, map[string]string{"status": "deleted"}))
}

func (c *ClientConn) handleSessionSend(req *protocol.Request) {
	var params protocol.SessionSendParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.Text == "" {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "text is required", nil))
		return
	}

	c.mu.Lock()
	sess := c.activeSess
	c.mu.Unlock()

	if sess == nil || (params.SessionID != "" && sess.ID() != params.SessionID) {
		if params.SessionID != "" {
			var err error
			sess, err = c.bridge.SessionManager().GetSession(params.SessionID)
			if err != nil {
				_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "session not found", nil))
				return
			}
			c.mu.Lock()
			c.activeSess = sess
			sess.AttachClient(c.clientID, c.eventCh)
			c.mu.Unlock()
		} else {
			_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "no active session attached", nil))
			return
		}
	}

	// Immediate accepted ACK
	_ = c.SendResponse(protocol.NewResponse(req.ID, map[string]string{"status": "accepted"}))

	// Stream agent execution asynchronously
	go func() {
		_, err := c.bridge.HandlePrompt(c.ctx, sess, fmt.Sprintf("%v", req.ID), &params)
		if err != nil {
			log.Printf("ahp: error handling prompt in session %s: %v", sess.ID(), err)
		}
	}()
}

func (c *ClientConn) handleToolApprove(req *protocol.Request) {
	var params protocol.ToolApproveParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.CallID == "" {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "callId is required", nil))
		return
	}

	c.mu.Lock()
	sess := c.activeSess
	c.mu.Unlock()

	if sess == nil {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "no active session", nil))
		return
	}

	ok := sess.ResolveApproval(params.CallID, params.Approved, params.Reason)
	if !ok {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeToolNotFound, "pending approval not found for callId: "+params.CallID, nil))
		return
	}

	_ = c.SendResponse(protocol.NewResponse(req.ID, map[string]string{"status": "resolved"}))
}

func (c *ClientConn) handleToolClientResult(req *protocol.Request) {
	var params protocol.ToolClientResultParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.CallID == "" {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "callId is required", nil))
		return
	}

	c.mu.Lock()
	sess := c.activeSess
	c.mu.Unlock()

	if sess == nil {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeSessionNotFound, "no active session", nil))
		return
	}

	ok := sess.ResolveClientTool(&params)
	if !ok {
		_ = c.SendResponse(protocol.NewErrorResponse(req.ID, protocol.CodeToolNotFound, "pending client tool not found for callId: "+params.CallID, nil))
		return
	}

	_ = c.SendResponse(protocol.NewResponse(req.ID, map[string]string{"status": "received"}))
}
