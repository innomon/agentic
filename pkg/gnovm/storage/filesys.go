package storage

import (
	"time"
)

// FileSys represents a GNO package file stored in SQLite.
type FileSys struct {
	Path      string
	Metadata  string
	Content   []byte
	Timestamp time.Time
}

func (f *FileSys) TableName() string {
	return "filesys"
}

// AgentSession stores GnoVM state snapshots.
type AgentSession struct {
	ID              uint
	CreatedAt       time.Time
	UpdatedAt       time.Time
	UserID          string
	SessionID       string
	VMState         []byte
	FriendshipScore int
	MoodTag         string
}
