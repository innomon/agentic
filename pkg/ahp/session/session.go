package session

import (
	"fmt"
	"sync"
	"time"

	"github.com/innomon/agentic/pkg/ahp/protocol"
)

// PendingApproval tracks an agent tool call awaiting user approval.
type PendingApproval struct {
	CallID            string
	ToolName          string
	Arguments         []byte
	ClientContributed bool
	ResponseCh        chan bool
	Reason            string
}

// ClientSubscription represents an attached client connection.
type ClientSubscription struct {
	ClientID string
	EventCh  chan *protocol.Request
}

// Session manages the multi-client state and event distribution for an AHP session.
type Session struct {
	mu        sync.RWMutex
	id        string
	userID    string
	title     string
	status    string
	createdAt time.Time
	updatedAt time.Time
	metadata  map[string]string
	turns     []protocol.MessageTurn

	// Client event subscriptions
	clients map[string]chan *protocol.Request

	// Pending tool approvals: callId -> PendingApproval
	pendingApprovals map[string]*PendingApproval

	// Pending client-contributed tool executions: callId -> response chan
	pendingClientTools map[string]chan *protocol.ToolClientResultParams
}

// NewSession creates an initialized Session.
func NewSession(id, userID, title string, metadata map[string]string) *Session {
	now := time.Now().UTC()
	if id == "" {
		id = fmt.Sprintf("session-%d", now.UnixNano())
	}
	if title == "" {
		title = "Agentic VS Code Session"
	}
	if metadata == nil {
		metadata = make(map[string]string)
	}

	return &Session{
		id:                 id,
		userID:             userID,
		title:              title,
		status:             "idle",
		createdAt:          now,
		updatedAt:          now,
		metadata:           metadata,
		turns:              make([]protocol.MessageTurn, 0),
		clients:            make(map[string]chan *protocol.Request),
		pendingApprovals:   make(map[string]*PendingApproval),
		pendingClientTools: make(map[string]chan *protocol.ToolClientResultParams),
	}
}

// ID returns the session ID.
func (s *Session) ID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.id
}

// UserID returns the session user ID.
func (s *Session) UserID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.userID
}

// Title returns the session title.
func (s *Session) Title() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.title
}

// Status returns the current session status.
func (s *Session) Status() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// SetStatus updates session status and broadcasts a status update.
func (s *Session) SetStatus(status string) {
	s.mu.Lock()
	s.status = status
	s.updatedAt = time.Now().UTC()
	s.mu.Unlock()

	notif, _ := protocol.NewNotification("session.status", map[string]any{
		"sessionId": s.id,
		"status":    status,
	})
	s.Broadcast(notif)
}

// AttachClient registers a client channel for receiving session notifications.
func (s *Session) AttachClient(clientID string, ch chan *protocol.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[clientID] = ch
}

// DetachClient removes a client channel.
func (s *Session) DetachClient(clientID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, clientID)
}

// ClientCount returns the number of active clients.
func (s *Session) ClientCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.clients)
}

// Broadcast distributes a notification frame to all attached clients.
func (s *Session) Broadcast(notif *protocol.Request) {
	if notif == nil {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, ch := range s.clients {
		select {
		case ch <- notif:
		default:
			// Non-blocking drop if client buffer is congested
		}
	}
}

// Snapshot returns an immutable snapshot of current session state.
func (s *Session) Snapshot() *protocol.SessionState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	turnsCopy := make([]protocol.MessageTurn, len(s.turns))
	copy(turnsCopy, s.turns)

	metaCopy := make(map[string]string, len(s.metadata))
	for k, v := range s.metadata {
		metaCopy[k] = v
	}

	return &protocol.SessionState{
		SessionID: s.id,
		Title:     s.title,
		Status:    s.status,
		Turns:     turnsCopy,
		Metadata:  metaCopy,
	}
}

// Summary returns a summary descriptor of the session.
func (s *Session) Summary() protocol.SessionSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return protocol.SessionSummary{
		SessionID:   s.id,
		UserID:      s.userID,
		Title:       s.title,
		Status:      s.status,
		CreatedAt:   s.createdAt.Format(time.RFC3339),
		UpdatedAt:   s.updatedAt.Format(time.RFC3339),
		ClientCount: len(s.clients),
	}
}

// AddTurn adds a new turn to the conversation history and broadcasts an update.
func (s *Session) AddTurn(turn protocol.MessageTurn) {
	s.mu.Lock()
	if turn.Timestamp == "" {
		turn.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	s.turns = append(s.turns, turn)
	s.updatedAt = time.Now().UTC()
	s.mu.Unlock()

	notif, _ := protocol.NewNotification("session.turnAdded", map[string]any{
		"sessionId": s.id,
		"turn":      turn,
	})
	s.Broadcast(notif)
}

// AppendDelta appends streaming text or thought content to the specified turn.
func (s *Session) AppendDelta(turnID, kind, delta string) {
	s.mu.Lock()
	for i := range s.turns {
		if s.turns[i].TurnID == turnID {
			if kind == "thought" {
				s.turns[i].Thought += delta
			} else {
				s.turns[i].Text += delta
			}
			s.updatedAt = time.Now().UTC()
			break
		}
	}
	s.mu.Unlock()

	notif, _ := protocol.NewNotification("agent.chunk", protocol.EventStreamChunk{
		SessionID: s.id,
		TurnID:    turnID,
		Kind:      kind,
		Delta:     delta,
	})
	s.Broadcast(notif)
}

// RegisterPendingApproval sets up a pending approval for a tool call.
func (s *Session) RegisterPendingApproval(callID, toolName string, args []byte, clientContributed bool) *PendingApproval {
	s.mu.Lock()
	defer s.mu.Unlock()

	pa := &PendingApproval{
		CallID:            callID,
		ToolName:          toolName,
		Arguments:         args,
		ClientContributed: clientContributed,
		ResponseCh:        make(chan bool, 1),
	}
	s.pendingApprovals[callID] = pa
	return pa
}

// ResolveApproval resolves a pending tool approval. Returns true if found.
func (s *Session) ResolveApproval(callID string, approved bool, reason string) bool {
	s.mu.Lock()
	pa, ok := s.pendingApprovals[callID]
	if ok {
		delete(s.pendingApprovals, callID)
		pa.Reason = reason
	}
	s.mu.Unlock()

	if !ok {
		return false
	}

	select {
	case pa.ResponseCh <- approved:
	default:
	}
	return true
}

// RegisterPendingClientTool registers a channel awaiting execution results from a client tool.
func (s *Session) RegisterPendingClientTool(callID string) chan *protocol.ToolClientResultParams {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch := make(chan *protocol.ToolClientResultParams, 1)
	s.pendingClientTools[callID] = ch
	return ch
}

// ResolveClientTool resolves a client-contributed tool execution result.
func (s *Session) ResolveClientTool(res *protocol.ToolClientResultParams) bool {
	s.mu.Lock()
	ch, ok := s.pendingClientTools[res.CallID]
	if ok {
		delete(s.pendingClientTools, res.CallID)
	}
	s.mu.Unlock()

	if !ok {
		return false
	}

	select {
	case ch <- res:
	default:
	}
	return true
}
