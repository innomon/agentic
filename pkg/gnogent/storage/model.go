package storage

import (
	"database/sql"
	"time"

	"github.com/innomon/agentic/pkg/gnovm"
)

const AgentSessionsDDL = `
CREATE TABLE IF NOT EXISTS agent_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL,
	session_id TEXT DEFAULT '',
	vm_state BLOB,
	created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_agent_sessions_user ON agent_sessions(user_id);
`

func EnsureAgentSessionsTable(db *sql.DB) error {
	_, err := db.Exec(AgentSessionsDDL)
	return err
}

type AgentSession struct {
	ID        uint
	CreatedAt time.Time
	UpdatedAt time.Time
	UserID    string
	SessionID string
	VMState   []byte
}

type SnapshotMetadata struct {
	ID        uint
	CreatedAt time.Time
}

type SQLSessionService struct {
	DB        *sql.DB
	VMWrapper *gnovm.AgentWrapper
}

func (s *SQLSessionService) GetSnapshotHistory(userID string) ([]SnapshotMetadata, error) {
	rows, err := s.DB.Query(`
		SELECT id, created_at
		FROM agent_sessions
		WHERE user_id = ?
		ORDER BY created_at DESC
		LIMIT 10
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SnapshotMetadata
	for rows.Next() {
		var m SnapshotMetadata
		if err := rows.Scan(&m.ID, &m.CreatedAt); err != nil {
			return nil, err
		}
		results = append(results, m)
	}
	return results, rows.Err()
}
