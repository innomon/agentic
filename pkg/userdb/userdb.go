package userdb

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"sqlite-p2p/pkg/p2p"
)

// ErrUserNotFound is returned when a user ID does not exist in UserDB.
var ErrUserNotFound = errors.New("user not found")

type UserStatus string

const (
	StatusActive    UserStatus = "Active"
	StatusPending   UserStatus = "Pending"
	StatusSuspended UserStatus = "Suspended"
)

type UserProfile struct {
	UserID   string   `json:"user_id"`
	Channels []string `json:"channels"`
	Roles    []string `json:"roles"`
}

type UserMetadata struct {
	UpdateTimestamp time.Time `json:"update_timestamp"`
	UpdatedBy       string    `json:"updated_by"`
	Channel         string    `json:"channel"`
}

// ProfileJSON wraps UserProfile for structural compatibility.
type ProfileJSON struct {
	UserProfile
}

// MetaJSON wraps UserMetadata for structural compatibility.
type MetaJSON struct {
	UserMetadata
}

type UserRecord struct {
	UserID   string      `json:"user_id"`
	Status   UserStatus  `json:"status"`
	Profile  ProfileJSON `json:"profile"`
	Metadata MetaJSON    `json:"metadata"`
}

func (UserRecord) TableName() string { return "users" }

// Options configures a sqlite-p2p backed UserDB.
type Options struct {
	DBPath     string
	DSN        string
	EnableWAL  bool
	SwarmTopic string
	SwarmPort  int
	Bootstrap  []string
}

const usersTableDDL = `
CREATE TABLE IF NOT EXISTS users (
	user_id TEXT PRIMARY KEY,
	status TEXT NOT NULL DEFAULT 'Pending',
	profile TEXT NOT NULL DEFAULT '{}',
	metadata TEXT NOT NULL DEFAULT '{}'
);
`

func resolveDBPath(dbPath, dsn string) string {
	p := strings.TrimSpace(dbPath)
	if p == "" {
		p = strings.TrimSpace(dsn)
	}
	if p == "" || strings.HasPrefix(p, "postgres://") || strings.HasPrefix(p, "postgresql://") {
		return ":memory:"
	}
	return p
}

func parseSwarmTopic(raw string) [32]byte {
	var topic [32]byte
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return topic
	}
	if len(clean) == 64 {
		if decoded, err := hex.DecodeString(clean); err == nil && len(decoded) == 32 {
			copy(topic[:], decoded)
			return topic
		}
	}
	copy(topic[:], []byte(clean))
	return topic
}

type UserDB struct {
	engine     *p2p.Engine
	db         *sql.DB
	mu         sync.RWMutex
	adminUsers map[string]bool
}

// OpenWithOptions initializes a sqlite-p2p backed UserDB.
func OpenWithOptions(opts Options) (*UserDB, error) {
	engine, err := p2p.OpenEngine(p2p.EngineOptions{
		DBPath:     resolveDBPath(opts.DBPath, opts.DSN),
		EnableWAL:  opts.EnableWAL,
		SwarmTopic: parseSwarmTopic(opts.SwarmTopic),
		SwarmPort:  opts.SwarmPort,
		Bootstrap:  opts.Bootstrap,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite-p2p engine for userdb: %w", err)
	}

	udb := &UserDB{
		engine:     engine,
		db:         engine.DB(),
		adminUsers: make(map[string]bool),
	}
	if err := udb.AutoMigrate(); err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("failed to initialize users table: %w", err)
	}
	return udb, nil
}

// Open opens a UserDB instance (supporting legacy driver/dsn arguments).
func Open(_, dsn string, _ bool) (*UserDB, error) {
	return OpenWithOptions(Options{DSN: dsn})
}

func NewUserDB(db *sql.DB) *UserDB {
	return &UserDB{db: db, adminUsers: make(map[string]bool)}
}

func (u *UserDB) Close() error {
	if u.engine != nil {
		return u.engine.Close()
	}
	if u.db != nil {
		return u.db.Close()
	}
	return nil
}

func (u *UserDB) AutoMigrate() error {
	_, err := u.db.Exec(usersTableDDL)
	return err
}

func (u *UserDB) SetAdminUsers(admins []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.adminUsers = make(map[string]bool, len(admins))
	for _, id := range admins {
		u.adminUsers[id] = true
	}
}

func (u *UserDB) IsAdmin(userID string) bool {
	u.mu.RLock()
	defer u.mu.RUnlock()
	return u.adminUsers[userID]
}

func (u *UserDB) GetUser(ctx context.Context, userID string) (*UserRecord, error) {
	row := u.db.QueryRowContext(ctx, `
		SELECT user_id, status, profile, metadata
		FROM users
		WHERE user_id = ?
	`, userID)

	var rec UserRecord
	var statusStr, profileStr, metaStr string
	if err := row.Scan(&rec.UserID, &statusStr, &profileStr, &metaStr); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("failed to get user %q: %w", userID, ErrUserNotFound)
		}
		return nil, fmt.Errorf("failed to get user %q: %w", userID, err)
	}
	rec.Status = UserStatus(statusStr)
	if profileStr != "" {
		_ = json.Unmarshal([]byte(profileStr), &rec.Profile.UserProfile)
	}
	if metaStr != "" {
		_ = json.Unmarshal([]byte(metaStr), &rec.Metadata.UserMetadata)
	}
	return &rec, nil
}

func (u *UserDB) CreateUser(ctx context.Context, rec *UserRecord) error {
	status := rec.Status
	if status == "" {
		status = StatusPending
	}
	profBytes, err := json.Marshal(rec.Profile.UserProfile)
	if err != nil {
		return err
	}
	metaBytes, err := json.Marshal(rec.Metadata.UserMetadata)
	if err != nil {
		return err
	}
	_, err = u.db.ExecContext(ctx, `
		INSERT INTO users (user_id, status, profile, metadata)
		VALUES (?, ?, ?, ?)
	`, rec.UserID, string(status), string(profBytes), string(metaBytes))
	if err != nil {
		return fmt.Errorf("failed to create user %q: %w", rec.UserID, err)
	}
	return nil
}

func (u *UserDB) UpdateUser(ctx context.Context, rec *UserRecord, callerID string) error {
	if err := rejectAdminRole(rec.Profile.Roles); err != nil {
		return err
	}
	rec.Metadata.UpdateTimestamp = time.Now().UTC()
	rec.Metadata.UpdatedBy = callerID

	profBytes, err := json.Marshal(rec.Profile.UserProfile)
	if err != nil {
		return err
	}
	metaBytes, err := json.Marshal(rec.Metadata.UserMetadata)
	if err != nil {
		return err
	}

	_, err = u.db.ExecContext(ctx, `
		INSERT INTO users (user_id, status, profile, metadata)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			status = excluded.status,
			profile = excluded.profile,
			metadata = excluded.metadata
	`, rec.UserID, string(rec.Status), string(profBytes), string(metaBytes))
	if err != nil {
		return fmt.Errorf("failed to update user %q: %w", rec.UserID, err)
	}
	return nil
}

func (u *UserDB) DeleteUser(ctx context.Context, userID string) error {
	if _, err := u.db.ExecContext(ctx, `DELETE FROM users WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("failed to delete user %q: %w", userID, err)
	}
	return nil
}

func (u *UserDB) SetStatus(ctx context.Context, userID string, status UserStatus, callerID string) error {
	metaBytes, _ := json.Marshal(UserMetadata{
		UpdateTimestamp: time.Now().UTC(),
		UpdatedBy:       callerID,
	})
	res, err := u.db.ExecContext(ctx, `
		UPDATE users
		SET status = ?, metadata = ?
		WHERE user_id = ?
	`, string(status), string(metaBytes), userID)
	if err != nil {
		return fmt.Errorf("failed to set status for user %q: %w", userID, err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("user %q not found", userID)
	}
	return nil
}

func (u *UserDB) SetRoles(ctx context.Context, userID string, roles []string, callerID string) error {
	if err := rejectAdminRole(roles); err != nil {
		return err
	}

	rec, err := u.GetUser(ctx, userID)
	if err != nil {
		return err
	}

	rec.Profile.Roles = roles
	return u.UpdateUser(ctx, rec, callerID)
}

func (u *UserDB) SetChannels(ctx context.Context, userID string, channels []string, callerID string) error {
	rec, err := u.GetUser(ctx, userID)
	if err != nil {
		return err
	}

	rec.Profile.Channels = channels
	return u.UpdateUser(ctx, rec, callerID)
}

func (u *UserDB) GetUserRoles(ctx context.Context, userID string) ([]string, error) {
	rec, err := u.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	roles := make([]string, len(rec.Profile.Roles))
	copy(roles, rec.Profile.Roles)

	if u.IsAdmin(userID) {
		roles = append(roles, "admin")
	}

	return roles, nil
}

func rejectAdminRole(roles []string) error {
	for _, r := range roles {
		if strings.ToLower(r) == "admin" {
			return fmt.Errorf("admin role cannot be set via database; configure admin users in application config")
		}
	}
	return nil
}
