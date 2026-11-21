package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/adk/v2/session"
	"sqlite-p2p/pkg/p2p"
)

// Options configures a sqlite-p2p backed storage service.
type Options struct {
	DBPath     string
	DSN        string
	EnableWAL  bool
	SwarmTopic string
	SwarmPort  int
	Bootstrap  []string
}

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

// OpenP2PEngine opens a sqlite-p2p Engine from Options.
func OpenP2PEngine(opts Options) (*p2p.Engine, error) {
	return p2p.OpenEngine(p2p.EngineOptions{
		DBPath:     resolveDBPath(opts.DBPath, opts.DSN),
		EnableWAL:  opts.EnableWAL,
		SwarmTopic: parseSwarmTopic(opts.SwarmTopic),
		SwarmPort:  opts.SwarmPort,
		Bootstrap:  opts.Bootstrap,
	})
}

const gnogentSessionsDDL = `
CREATE TABLE IF NOT EXISTS gnogent_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	app_name TEXT NOT NULL,
	user_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	state_json TEXT NOT NULL DEFAULT '{}',
	updated_at DATETIME NOT NULL,
	UNIQUE(app_name, user_id, session_id)
);
CREATE TABLE IF NOT EXISTS gnogent_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	app_name TEXT NOT NULL,
	user_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	ordering INTEGER NOT NULL,
	event_json TEXT NOT NULL,
	timestamp DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_gnogent_evt_sess ON gnogent_events(app_name, user_id, session_id);
`

// GnogentSessionService implements session.Service backed by sqlite-p2p (*sql.DB).
type GnogentSessionService struct {
	engine *p2p.Engine
	db     *sql.DB
}

// OpenGnogentSessionService opens a sqlite-p2p backed GnogentSessionService.
func OpenGnogentSessionService(opts Options) (*GnogentSessionService, error) {
	engine, err := OpenP2PEngine(opts)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite-p2p session engine: %w", err)
	}
	svc := &GnogentSessionService{
		engine: engine,
		db:     engine.DB(),
	}
	if err := svc.AutoMigrate(); err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("failed to initialize session schema: %w", err)
	}
	return svc, nil
}

// NewGnogentSessionService creates a GnogentSessionService from an existing *sql.DB.
func NewGnogentSessionService(db *sql.DB) *GnogentSessionService {
	return &GnogentSessionService{db: db}
}

func (s *GnogentSessionService) AutoMigrate() error {
	_, err := s.db.Exec(gnogentSessionsDDL)
	return err
}

func (s *GnogentSessionService) Close() error {
	if s.engine != nil {
		return s.engine.Close()
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *GnogentSessionService) Create(ctx context.Context, req *session.CreateRequest) (*session.CreateResponse, error) {
	if req.AppName == "" || req.UserID == "" {
		return nil, fmt.Errorf("app_name and user_id are required, got app_name: %q, user_id: %q", req.AppName, req.UserID)
	}

	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = uuid.NewString()
	}

	state := req.State
	if state == nil {
		state = make(map[string]any)
	}

	now := time.Now().UTC()
	persistState := filterTempKeys(state)
	stateBytes, err := json.Marshal(persistState)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal session state: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO gnogent_sessions (app_name, user_id, session_id, state_json, updated_at)
		VALUES (?, ?, ?, ?, ?)
	`, req.AppName, req.UserID, sessionID, string(stateBytes), now)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	sess := &gnogentSession{
		id:        sessionID,
		appName:   req.AppName,
		userID:    req.UserID,
		state:     maps.Clone(state),
		updatedAt: now,
	}

	return &session.CreateResponse{Session: sess}, nil
}

func (s *GnogentSessionService) Get(ctx context.Context, req *session.GetRequest) (*session.GetResponse, error) {
	if req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return nil, fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", req.AppName, req.UserID, req.SessionID)
	}

	row := s.db.QueryRowContext(ctx, `
		SELECT state_json, updated_at
		FROM gnogent_sessions
		WHERE app_name = ? AND user_id = ? AND session_id = ?
	`, req.AppName, req.UserID, req.SessionID)

	var stateStr string
	var updatedAt time.Time
	if err := row.Scan(&stateStr, &updatedAt); err != nil {
		return nil, fmt.Errorf("session %q not found: %w", req.SessionID, err)
	}

	state := make(map[string]any)
	if stateStr != "" {
		_ = json.Unmarshal([]byte(stateStr), &state)
	}

	events, err := s.loadEvents(ctx, req.AppName, req.UserID, req.SessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to load events: %w", err)
	}

	if req.NumRecentEvents > 0 && len(events) > req.NumRecentEvents {
		events = events[len(events)-req.NumRecentEvents:]
	}
	if !req.After.IsZero() && len(events) > 0 {
		idx := sort.Search(len(events), func(i int) bool {
			return !events[i].Timestamp.Before(req.After)
		})
		events = events[idx:]
	}

	sess := &gnogentSession{
		id:        req.SessionID,
		appName:   req.AppName,
		userID:    req.UserID,
		state:     state,
		events:    events,
		updatedAt: updatedAt,
	}

	return &session.GetResponse{Session: sess}, nil
}

func (s *GnogentSessionService) List(ctx context.Context, req *session.ListRequest) (*session.ListResponse, error) {
	if req.AppName == "" {
		return nil, fmt.Errorf("app_name is required, got app_name: %q", req.AppName)
	}

	var rows *sql.Rows
	var err error
	if req.UserID != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT session_id, app_name, user_id, state_json, updated_at
			FROM gnogent_sessions
			WHERE app_name = ? AND user_id = ?
		`, req.AppName, req.UserID)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT session_id, app_name, user_id, state_json, updated_at
			FROM gnogent_sessions
			WHERE app_name = ?
		`, req.AppName)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []session.Session
	for rows.Next() {
		var sid, appName, userID, stateStr string
		var updatedAt time.Time
		if err := rows.Scan(&sid, &appName, &userID, &stateStr, &updatedAt); err != nil {
			return nil, err
		}
		st := make(map[string]any)
		if stateStr != "" {
			_ = json.Unmarshal([]byte(stateStr), &st)
		}
		sessions = append(sessions, &gnogentSession{
			id:        sid,
			appName:   appName,
			userID:    userID,
			state:     st,
			updatedAt: updatedAt,
		})
	}

	return &session.ListResponse{Sessions: sessions}, rows.Err()
}

func (s *GnogentSessionService) Delete(ctx context.Context, req *session.DeleteRequest) error {
	if req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", req.AppName, req.UserID, req.SessionID)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM gnogent_events WHERE app_name = ? AND user_id = ? AND session_id = ?`, req.AppName, req.UserID, req.SessionID); err != nil {
		return fmt.Errorf("failed to delete events: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM gnogent_sessions WHERE app_name = ? AND user_id = ? AND session_id = ?`, req.AppName, req.UserID, req.SessionID); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return tx.Commit()
}

func (s *GnogentSessionService) AppendEvent(ctx context.Context, curSession session.Session, event *session.Event) error {
	if curSession == nil {
		return fmt.Errorf("session is nil")
	}
	if event == nil {
		return fmt.Errorf("event is nil")
	}
	if event.Partial {
		return nil
	}

	sess, ok := curSession.(*gnogentSession)
	if !ok {
		return fmt.Errorf("unexpected session type %T", curSession)
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	sess.events = append(sess.events, event)
	sess.updatedAt = event.Timestamp

	if len(event.Actions.StateDelta) > 0 {
		for k, v := range event.Actions.StateDelta {
			if !strings.HasPrefix(k, session.KeyPrefixTemp) {
				sess.state[k] = v
			}
		}
	}

	eventBytes, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}
	persistState := filterTempKeys(sess.state)
	stateBytes, err := json.Marshal(persistState)
	if err != nil {
		return fmt.Errorf("failed to marshal state: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var maxOrder int
	_ = tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(ordering), -1)
		FROM gnogent_events
		WHERE app_name = ? AND user_id = ? AND session_id = ?
	`, sess.appName, sess.userID, sess.id).Scan(&maxOrder)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gnogent_events (app_name, user_id, session_id, ordering, event_json, timestamp)
		VALUES (?, ?, ?, ?, ?, ?)
	`, sess.appName, sess.userID, sess.id, maxOrder+1, string(eventBytes), event.Timestamp.UTC()); err != nil {
		return fmt.Errorf("failed to insert event: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE gnogent_sessions
		SET state_json = ?, updated_at = ?
		WHERE app_name = ? AND user_id = ? AND session_id = ?
	`, string(stateBytes), event.Timestamp.UTC(), sess.appName, sess.userID, sess.id); err != nil {
		return fmt.Errorf("failed to update session state: %w", err)
	}

	return tx.Commit()
}

func (s *GnogentSessionService) loadEvents(ctx context.Context, appName, userID, sessionID string) ([]*session.Event, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT event_json
		FROM gnogent_events
		WHERE app_name = ? AND user_id = ? AND session_id = ?
		ORDER BY ordering ASC
	`, appName, userID, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*session.Event
	for rows.Next() {
		var evtStr string
		if err := rows.Scan(&evtStr); err != nil {
			return nil, err
		}
		var evt session.Event
		if err := json.Unmarshal([]byte(evtStr), &evt); err == nil {
			events = append(events, &evt)
		}
	}
	return events, rows.Err()
}

func filterTempKeys(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if !strings.HasPrefix(k, session.KeyPrefixTemp) {
			out[k] = v
		}
	}
	return out
}

// gnogentSession implements session.Session.
type gnogentSession struct {
	id        string
	appName   string
	userID    string
	mu        sync.RWMutex
	state     map[string]any
	events    []*session.Event
	updatedAt time.Time
}

func (s *gnogentSession) ID() string      { return s.id }
func (s *gnogentSession) AppName() string { return s.appName }
func (s *gnogentSession) UserID() string  { return s.userID }
func (s *gnogentSession) State() session.State {
	return &gnogentState{mu: &s.mu, data: s.state}
}
func (s *gnogentSession) Events() session.Events {
	return gnogentEvents(s.events)
}
func (s *gnogentSession) LastUpdateTime() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.updatedAt
}

type gnogentState struct {
	mu   *sync.RWMutex
	data map[string]any
}

func (s *gnogentState) Get(key string) (any, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	val, ok := s.data[key]
	if !ok {
		return nil, session.ErrStateKeyNotExist
	}
	return val, nil
}

func (s *gnogentState) Set(key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = value
	return nil
}

func (s *gnogentState) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		s.mu.RLock()
		for k, v := range s.data {
			s.mu.RUnlock()
			if !yield(k, v) {
				return
			}
			s.mu.RLock()
		}
		s.mu.RUnlock()
	}
}

type gnogentEvents []*session.Event

func (e gnogentEvents) All() iter.Seq[*session.Event] {
	return func(yield func(*session.Event) bool) {
		for _, ev := range e {
			if !yield(ev) {
				return
			}
		}
	}
}

func (e gnogentEvents) Len() int { return len(e) }

func (e gnogentEvents) At(i int) *session.Event {
	if i >= 0 && i < len(e) {
		return e[i]
	}
	return nil
}

var _ session.Service = (*GnogentSessionService)(nil)
