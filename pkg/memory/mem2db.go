package memory

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"
	"unicode"

	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
	"sqlite-p2p/pkg/p2p"
)

// Options configures the sqlite-p2p backed DatabaseMemoryService.
type Options struct {
	DBPath     string
	DSN        string
	EnableWAL  bool
	SwarmTopic string
	SwarmPort  int
	Bootstrap  []string
}

const memoryEntriesDDL = `
CREATE TABLE IF NOT EXISTS memory_entries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	event_id TEXT DEFAULT '',
	app_name TEXT NOT NULL,
	user_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	author TEXT DEFAULT '',
	timestamp DATETIME,
	content TEXT,
	words TEXT
);
CREATE INDEX IF NOT EXISTS idx_mem_app_user ON memory_entries(app_name, user_id);
CREATE INDEX IF NOT EXISTS idx_mem_event_id ON memory_entries(event_id);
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

// OpenDatabaseMemoryServiceWithOptions opens a DatabaseMemoryService backed by sqlite-p2p.
func OpenDatabaseMemoryServiceWithOptions(opts Options) (*DatabaseMemoryService, error) {
	dbPath := resolveDBPath(opts.DBPath, opts.DSN)
	p2pOpts := p2p.EngineOptions{
		DBPath:     dbPath,
		EnableWAL:  opts.EnableWAL,
		SwarmTopic: parseSwarmTopic(opts.SwarmTopic),
		SwarmPort:  opts.SwarmPort,
		Bootstrap:  opts.Bootstrap,
	}

	engine, err := p2p.OpenEngine(p2pOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite-p2p engine: %w", err)
	}

	svc := &DatabaseMemoryService{
		engine: engine,
		db:     engine.DB(),
	}
	if err := svc.AutoMigrate(); err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("failed to initialize memory schema: %w", err)
	}
	return svc, nil
}

// OpenDatabaseMemoryService opens a DatabaseMemoryService for backward compatibility.
func OpenDatabaseMemoryService(_, dsn string, autoMigrate bool) (*DatabaseMemoryService, error) {
	return OpenDatabaseMemoryServiceWithOptions(Options{DSN: dsn})
}

// storageMemoryEntry represents a single row in the 'memory_entries' table.
type storageMemoryEntry struct {
	ID        uint
	EventID   string
	AppName   string
	UserID    string
	SessionID string
	Author    string
	Timestamp time.Time
	Content   *genai.Content
	Words     map[string]struct{}
}

var (
	_ memory.Service    = (*DatabaseMemoryService)(nil)
	_ memory.EventAdder = (*DatabaseMemoryService)(nil)
)

// DatabaseMemoryService implements memory.Service and memory.EventAdder backed by sqlite-p2p.
type DatabaseMemoryService struct {
	engine *p2p.Engine
	db     *sql.DB
}

// NewDatabaseMemoryService creates a DatabaseMemoryService from an existing *sql.DB.
func NewDatabaseMemoryService(db *sql.DB) *DatabaseMemoryService {
	return &DatabaseMemoryService{db: db}
}

// AutoMigrate ensures the memory_entries table schema is created.
func (s *DatabaseMemoryService) AutoMigrate() error {
	_, err := s.db.Exec(memoryEntriesDDL)
	return err
}

// Close closes the underlying sqlite-p2p engine or database connection.
func (s *DatabaseMemoryService) Close() error {
	if s.engine != nil {
		return s.engine.Close()
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func buildMemoryEntry(appName, userID, sid string, event *session.Event) (storageMemoryEntry, bool) {
	if event == nil || event.LLMResponse.Content == nil {
		return storageMemoryEntry{}, false
	}

	words := make(map[string]struct{})
	var visibleParts []*genai.Part
	for _, part := range event.LLMResponse.Content.Parts {
		if part == nil || part.Thought {
			continue
		}
		visibleParts = append(visibleParts, part)
		if part.Text == "" {
			continue
		}
		maps.Copy(words, extractWords(part.Text))
	}

	if len(words) == 0 {
		return storageMemoryEntry{}, false
	}

	contentCopy := *event.LLMResponse.Content
	contentCopy.Parts = visibleParts

	return storageMemoryEntry{
		EventID:   event.ID,
		AppName:   appName,
		UserID:    userID,
		SessionID: sid,
		Author:    event.Author,
		Timestamp: event.Timestamp,
		Content:   &contentCopy,
		Words:     words,
	}, true
}

func marshalEntryFields(e storageMemoryEntry) (string, string, error) {
	var contentStr string
	if e.Content != nil {
		b, err := json.Marshal(e.Content)
		if err != nil {
			return "", "", err
		}
		contentStr = string(b)
	}
	wordList := make([]string, 0, len(e.Words))
	for w := range e.Words {
		wordList = append(wordList, w)
	}
	wb, err := json.Marshal(wordList)
	if err != nil {
		return "", "", err
	}
	return contentStr, string(wb), nil
}

// AddSessionToMemory ingests a session's LLM responses into the database.
// Re-adding the same session replaces its previous entries.
func (s *DatabaseMemoryService) AddSessionToMemory(ctx context.Context, curSession session.Session) error {
	if curSession == nil {
		return fmt.Errorf("memory: session must not be nil")
	}
	appName := curSession.AppName()
	userID := curSession.UserID()
	sid := curSession.ID()

	var entries []storageMemoryEntry
	if events := curSession.Events(); events != nil {
		for event := range events.All() {
			if entry, ok := buildMemoryEntry(appName, userID, sid, event); ok {
				entries = append(entries, entry)
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_entries WHERE app_name = ? AND user_id = ? AND session_id = ?`, appName, userID, sid); err != nil {
		return fmt.Errorf("failed to clear old memory entries: %w", err)
	}

	if len(entries) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO memory_entries (event_id, app_name, user_id, session_id, author, timestamp, content, words)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, e := range entries {
			cStr, wStr, err := marshalEntryFields(e)
			if err != nil {
				return err
			}
			if _, err := stmt.ExecContext(ctx, e.EventID, e.AppName, e.UserID, e.SessionID, e.Author, e.Timestamp.UTC(), cStr, wStr); err != nil {
				return fmt.Errorf("failed to insert memory entry: %w", err)
			}
		}
	}

	return tx.Commit()
}

// AddEventsToMemory appends an incremental batch of events to the database memory service.
func (s *DatabaseMemoryService) AddEventsToMemory(ctx context.Context, req *memory.AddEventsRequest) error {
	if req == nil {
		return fmt.Errorf("memory: AddEventsRequest must not be nil")
	}

	var entries []storageMemoryEntry
	for _, event := range req.Events {
		if entry, ok := buildMemoryEntry(req.AppName, req.UserID, req.SessionID, event); ok {
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT event_id FROM memory_entries WHERE app_name = ? AND user_id = ? AND session_id = ? AND event_id != ''`, req.AppName, req.UserID, req.SessionID)
	if err != nil {
		return fmt.Errorf("failed to check existing memory entries: %w", err)
	}
	existingIDs := make(map[string]struct{})
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err == nil && eid != "" {
			existingIDs[eid] = struct{}{}
		}
	}
	rows.Close()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO memory_entries (event_id, app_name, user_id, session_id, author, timestamp, content, words)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, entry := range entries {
		if entry.EventID != "" {
			if _, exists := existingIDs[entry.EventID]; exists {
				continue
			}
			existingIDs[entry.EventID] = struct{}{}
		}
		cStr, wStr, err := marshalEntryFields(entry)
		if err != nil {
			return err
		}
		if _, err := stmt.ExecContext(ctx, entry.EventID, entry.AppName, entry.UserID, entry.SessionID, entry.Author, entry.Timestamp.UTC(), cStr, wStr); err != nil {
			return fmt.Errorf("failed to insert incremental memory entries: %w", err)
		}
	}

	return tx.Commit()
}

// SearchMemory returns memory entries matching the query by keyword intersection,
// scoped to the given AppName and UserID.
func (s *DatabaseMemoryService) SearchMemory(ctx context.Context, req *memory.SearchRequest) (*memory.SearchResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("memory: SearchRequest must not be nil")
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT event_id, author, timestamp, content, words
		FROM memory_entries
		WHERE app_name = ? AND user_id = ?
		ORDER BY id ASC
	`, req.AppName, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to search memory: %w", err)
	}
	defer rows.Close()

	queryWords := extractWords(req.Query)
	if len(queryWords) == 0 {
		return &memory.SearchResponse{}, nil
	}

	res := &memory.SearchResponse{}
	for rows.Next() {
		var eventID, author, contentStr, wordsStr string
		var ts time.Time
		if err := rows.Scan(&eventID, &author, &ts, &contentStr, &wordsStr); err != nil {
			return nil, err
		}

		var wordList []string
		_ = json.Unmarshal([]byte(wordsStr), &wordList)
		wordMap := make(map[string]struct{}, len(wordList))
		for _, w := range wordList {
			wordMap[w] = struct{}{}
		}

		if checkMapsIntersect(wordMap, queryWords) {
			var content *genai.Content
			if contentStr != "" {
				_ = json.Unmarshal([]byte(contentStr), &content)
			}
			res.Memories = append(res.Memories, memory.Entry{
				ID:        eventID,
				Content:   content,
				Author:    author,
				Timestamp: ts,
			})
		}
	}

	return res, rows.Err()
}

func checkMapsIntersect(m1, m2 map[string]struct{}) bool {
	if len(m1) == 0 || len(m2) == 0 {
		return false
	}
	if len(m1) > len(m2) {
		m1, m2 = m2, m1
	}
	for k := range m1 {
		if _, ok := m2[k]; ok {
			return true
		}
	}
	return false
}

func extractWords(text string) map[string]struct{} {
	res := make(map[string]struct{})
	for s := range strings.FieldsFuncSeq(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_'
	}) {
		if s == "" {
			continue
		}
		res[strings.ToLower(s)] = struct{}{}
	}
	return res
}
