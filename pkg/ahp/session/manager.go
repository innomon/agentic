package session

import (
	"fmt"
	"sync"

	"github.com/innomon/agentic/pkg/ahp/protocol"
)

// Manager holds and coordinates active AHP sessions.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewManager creates a new session Manager.
func NewManager() *Manager {
	return &Manager{
		sessions: make(map[string]*Session),
	}
}

// CreateSession creates and registers a new Session.
func (m *Manager) CreateSession(id, userID, title string, metadata map[string]string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if id != "" {
		if _, exists := m.sessions[id]; exists {
			return nil, fmt.Errorf("session already exists: %s", id)
		}
	}

	sess := NewSession(id, userID, title, metadata)
	m.sessions[sess.ID()] = sess
	return sess, nil
}

// GetSession retrieves an active session by ID.
func (m *Manager) GetSession(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sess, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	return sess, nil
}

// GetOrCreateSession retrieves an active session or creates it if not found.
func (m *Manager) GetOrCreateSession(id, userID, title string, metadata map[string]string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()

	if id != "" {
		if sess, ok := m.sessions[id]; ok {
			return sess
		}
	}

	sess := NewSession(id, userID, title, metadata)
	m.sessions[sess.ID()] = sess
	return sess
}

// DeleteSession deletes a session by ID.
func (m *Manager) DeleteSession(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.sessions[id]; !ok {
		return fmt.Errorf("session not found: %s", id)
	}
	delete(m.sessions, id)
	return nil
}

// ListSessions returns summaries for all active sessions.
func (m *Manager) ListSessions() []protocol.SessionSummary {
	m.mu.RLock()
	defer m.mu.RUnlock()

	summaries := make([]protocol.SessionSummary, 0, len(m.sessions))
	for _, sess := range m.sessions {
		summaries = append(summaries, sess.Summary())
	}
	return summaries
}
