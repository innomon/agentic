package protocol

import (
	"encoding/json"
	"fmt"
)

// JSON-RPC 2.0 version constant.
const JSONRPCVersion = "2.0"

// Standard JSON-RPC 2.0 error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603

	// AHP specific error codes (-32000 to -32099)
	CodeSessionNotFound      = -32000
	CodeSessionBusy          = -32001
	CodeToolNotFound         = -32002
	CodeToolExecutionFailed  = -32003
	CodeApprovalRejected     = -32004
	CodeUnauthorized         = -32005
	CodeClientToolTimeout    = -32006
	CodeSessionAlreadyExists = -32007
)

// Request represents a JSON-RPC 2.0 request or notification.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"` // nil for notifications
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// IsNotification returns true if the request does not expect a response (ID is nil).
func (r *Request) IsNotification() bool {
	return r.ID == nil
}

// Response represents a JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string       `json:"jsonrpc"`
	ID      any          `json:"id"`
	Result  any          `json:"result,omitempty"`
	Error   *ErrorObject `json:"error,omitempty"`
}

// ErrorObject represents a JSON-RPC 2.0 error object.
type ErrorObject struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *ErrorObject) Error() string {
	return fmt.Sprintf("jsonrpc error (%d): %s", e.Code, e.Message)
}

// NewResponse creates a successful JSON-RPC 2.0 response.
func NewResponse(id any, result any) *Response {
	return &Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Result:  result,
	}
}

// NewErrorResponse creates an error JSON-RPC 2.0 response.
func NewErrorResponse(id any, code int, message string, data any) *Response {
	return &Response{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error: &ErrorObject{
			Code:    code,
			Message: message,
			Data:    data,
		},
	}
}

// NewNotification creates a JSON-RPC 2.0 notification frame.
func NewNotification(method string, params any) (*Request, error) {
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("marshal notification params: %w", err)
		}
		raw = b
	}
	return &Request{
		JSONRPC: JSONRPCVersion,
		Method:  method,
		Params:  raw,
	}, nil
}

// ClientInfo details the connecting client.
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// HostInfo details the Agent Host server.
type HostInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ClientCapabilities represents features supported by the client.
type ClientCapabilities struct {
	Streaming         bool `json:"streaming"`
	ToolApprovals     bool `json:"toolApprovals"`
	ClientTools       bool `json:"clientTools"`
	MultiClientSync   bool `json:"multiClientSync"`
	TerminalExecution bool `json:"terminalExecution"`
	WorkspaceEdits    bool `json:"workspaceEdits"`
}

// HostCapabilities represents features supported by the Agent Host.
type HostCapabilities struct {
	MultiClient       bool     `json:"multiClient"`
	SessionPersistence bool    `json:"sessionPersistence"`
	Streaming         bool     `json:"streaming"`
	ClientTools       bool     `json:"clientTools"`
	ServerTools       []string `json:"serverTools,omitempty"`
	SupportedTransports []string `json:"supportedTransports"`
}

// InitializeParams is sent in the `initialize` method.
type InitializeParams struct {
	ProtocolVersion string             `json:"protocolVersion"`
	ClientInfo      ClientInfo         `json:"clientInfo"`
	Capabilities    ClientCapabilities `json:"capabilities"`
}

// InitializeResult is returned from `initialize`.
type InitializeResult struct {
	ProtocolVersion string           `json:"protocolVersion"`
	HostInfo        HostInfo         `json:"hostInfo"`
	Capabilities    HostCapabilities `json:"capabilities"`
}

// SessionCreateParams defines parameters for `session.create`.
type SessionCreateParams struct {
	SessionID string            `json:"sessionId,omitempty"`
	UserID    string            `json:"userId,omitempty"`
	Title     string            `json:"title,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// SessionCreateResult is returned from `session.create`.
type SessionCreateResult struct {
	SessionID string        `json:"sessionId"`
	Title     string        `json:"title"`
	CreatedAt string        `json:"createdAt"`
	State     *SessionState `json:"state"`
}

// SessionAttachParams defines parameters for `session.attach`.
type SessionAttachParams struct {
	SessionID    string             `json:"sessionId"`
	ClientID     string             `json:"clientId,omitempty"`
	Capabilities ClientCapabilities `json:"capabilities,omitempty"`
}

// SessionAttachResult is returned from `session.attach`.
type SessionAttachResult struct {
	SessionID string        `json:"sessionId"`
	State     *SessionState `json:"state"`
}

// SessionDetachParams defines parameters for `session.detach`.
type SessionDetachParams struct {
	SessionID string `json:"sessionId"`
	ClientID  string `json:"clientId,omitempty"`
}

// SessionListResult is returned from `session.list`.
type SessionListResult struct {
	Sessions []SessionSummary `json:"sessions"`
}

// SessionSummary summarizes an active or stored session.
type SessionSummary struct {
	SessionID   string `json:"sessionId"`
	UserID      string `json:"userId"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	ClientCount int    `json:"clientCount"`
}

// ToolDefinition describes a tool (either server-side or client-contributed).
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"` // JSON Schema
	RequiresApproval bool       `json:"requiresApproval,omitempty"`
}

// SessionSendParams defines parameters for sending a prompt to the agent.
type SessionSendParams struct {
	SessionID   string           `json:"sessionId"`
	UserID      string           `json:"userId,omitempty"`
	Text        string           `json:"text"`
	Attachments []Attachment     `json:"attachments,omitempty"`
	ClientTools []ToolDefinition `json:"clientTools,omitempty"`
}

// Attachment holds inline or referenced file attachment data.
type Attachment struct {
	Path     string `json:"path,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Content  string `json:"content,omitempty"` // base64 or raw text
}

// SessionCancelParams defines parameters for cancelling execution.
type SessionCancelParams struct {
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason,omitempty"`
}

// ToolApproveParams defines parameters for approving/rejecting a tool call.
type ToolApproveParams struct {
	SessionID string `json:"sessionId"`
	CallID    string `json:"callId"`
	Approved  bool   `json:"approved"`
	Reason    string `json:"reason,omitempty"`
}

// ToolClientResultParams holds the response when a client executes a client-contributed tool.
type ToolClientResultParams struct {
	SessionID string `json:"sessionId"`
	CallID    string `json:"callId"`
	Result    any    `json:"result,omitempty"`
	Error     string `json:"error,omitempty"`
}

// EventStreamChunk represents a streaming text or thought delta from the agent.
type EventStreamChunk struct {
	SessionID string `json:"sessionId"`
	TurnID    string `json:"turnId"`
	Author    string `json:"author,omitempty"`
	Kind      string `json:"kind"` // "text", "thought", "status"
	Delta     string `json:"delta"`
	IsFinal   bool   `json:"isFinal,omitempty"`
}

// EventToolCall represents an agent tool invocation.
type EventToolCall struct {
	SessionID         string          `json:"sessionId"`
	TurnID            string          `json:"turnId"`
	CallID            string          `json:"callId"`
	ToolName          string          `json:"toolName"`
	Arguments         json.RawMessage `json:"arguments"`
	NeedsApproval     bool            `json:"needsApproval"`
	ClientContributed bool            `json:"clientContributed"`
}

// EventToolResult represents the outcome of a tool execution.
type EventToolResult struct {
	SessionID string `json:"sessionId"`
	TurnID    string `json:"turnId"`
	CallID    string `json:"callId"`
	ToolName  string `json:"toolName"`
	Result    any    `json:"result,omitempty"`
	Error     string `json:"error,omitempty"`
}

// MessageTurn represents a single user or assistant turn in a session.
type MessageTurn struct {
	TurnID    string `json:"turnId"`
	Role      string `json:"role"` // "user", "assistant", "system"
	Text      string `json:"text"`
	Thought   string `json:"thought,omitempty"`
	Status    string `json:"status"` // "pending", "streaming", "completed", "error"
	Timestamp string `json:"timestamp"`
}

// SessionState captures the full state of a session.
type SessionState struct {
	SessionID string        `json:"sessionId"`
	Title     string        `json:"title"`
	Status    string        `json:"status"` // "idle", "busy", "waiting_approval", "error"
	Turns     []MessageTurn `json:"turns"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}
