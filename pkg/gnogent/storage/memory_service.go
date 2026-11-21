package storage

import (
	"context"
	"database/sql"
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

const gnogentMemoryDDL = `
CREATE TABLE IF NOT EXISTS gnogent_memory_entries (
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
CREATE INDEX IF NOT EXISTS idx_gnogent_mem_app_user ON gnogent_memory_entries(app_name, user_id);
`

var (
	_ memory.Service    = (*GnogentMemoryService)(nil)
	_ memory.EventAdder = (*GnogentMemoryService)(nil)
)

type GnogentMemoryService struct {
	engine *p2p.Engine
	db     *sql.DB
}

func OpenGnogentMemoryService(opts Options) (*GnogentMemoryService, error) {
	engine, err := OpenP2PEngine(opts)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite-p2p memory engine: %w", err)
	}
	svc := &GnogentMemoryService{
		engine: engine,
		db:     engine.DB(),
	}
	if err := svc.AutoMigrate(); err != nil {
		_ = engine.Close()
		return nil, fmt.Errorf("failed to initialize gnogent memory schema: %w", err)
	}
	return svc, nil
}

func NewGnogentMemoryService(db *sql.DB) *GnogentMemoryService {
	return &GnogentMemoryService{db: db}
}

func (s *GnogentMemoryService) Close() error {
	if s.engine != nil {
		return s.engine.Close()
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *GnogentMemoryService) AutoMigrate() error {
	_, err := s.db.Exec(gnogentMemoryDDL)
	return err
}

type gnogentMemoryEntry struct {
	EventID   string
	AppName   string
	UserID    string
	SessionID string
	Author    string
	Timestamp time.Time
	Content   *genai.Content
	Words     map[string]struct{}
}

func buildGnogentMemoryEntry(appName, userID, sid string, event *session.Event) (gnogentMemoryEntry, bool) {
	if event == nil || event.LLMResponse.Content == nil {
		return gnogentMemoryEntry{}, false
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
		maps.Copy(words, gnogentExtractWords(part.Text))
	}

	if len(words) == 0 {
		return gnogentMemoryEntry{}, false
	}

	contentCopy := *event.LLMResponse.Content
	contentCopy.Parts = visibleParts

	return gnogentMemoryEntry{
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

func marshalGnogentEntry(e gnogentMemoryEntry) (string, string, error) {
	var contentStr string
	if e.Content != nil {
		b, err := json.Marshal(e.Content)
		if err != nil {
			return "", "", err
		}
		contentStr = string(b)
	}
	keys := make([]string, 0, len(e.Words))
	for k := range e.Words {
		keys = append(keys, k)
	}
	wb, err := json.Marshal(keys)
	if err != nil {
		return "", "", err
	}
	return contentStr, string(wb), nil
}

func (s *GnogentMemoryService) AddSessionToMemory(ctx context.Context, curSession session.Session) error {
	if curSession == nil {
		return fmt.Errorf("memory: session must not be nil")
	}
	appName := curSession.AppName()
	userID := curSession.UserID()
	sid := curSession.ID()

	var entries []gnogentMemoryEntry
	if events := curSession.Events(); events != nil {
		for event := range events.All() {
			if entry, ok := buildGnogentMemoryEntry(appName, userID, sid, event); ok {
				entries = append(entries, entry)
			}
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM gnogent_memory_entries WHERE app_name = ? AND user_id = ? AND session_id = ?`, appName, userID, sid); err != nil {
		return fmt.Errorf("failed to clear old memory entries: %w", err)
	}

	if len(entries) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO gnogent_memory_entries (event_id, app_name, user_id, session_id, author, timestamp, content, words)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, e := range entries {
			cStr, wStr, err := marshalGnogentEntry(e)
			if err != nil {
				return err
			}
			if _, err := stmt.ExecContext(ctx, e.EventID, e.AppName, e.UserID, e.SessionID, e.Author, e.Timestamp.UTC(), cStr, wStr); err != nil {
				return fmt.Errorf("failed to insert memory entries: %w", err)
			}
		}
	}

	return tx.Commit()
}

func (s *GnogentMemoryService) AddEventsToMemory(ctx context.Context, req *memory.AddEventsRequest) error {
	if req == nil {
		return fmt.Errorf("memory: AddEventsRequest must not be nil")
	}
	var entries []gnogentMemoryEntry
	for _, event := range req.Events {
		if entry, ok := buildGnogentMemoryEntry(req.AppName, req.UserID, req.SessionID, event); ok {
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

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO gnogent_memory_entries (event_id, app_name, user_id, session_id, author, timestamp, content, words)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range entries {
		cStr, wStr, err := marshalGnogentEntry(e)
		if err != nil {
			return err
		}
		if _, err := stmt.ExecContext(ctx, e.EventID, e.AppName, e.UserID, e.SessionID, e.Author, e.Timestamp.UTC(), cStr, wStr); err != nil {
			return fmt.Errorf("failed to insert incremental memory entries: %w", err)
		}
	}
	return tx.Commit()
}

func (s *GnogentMemoryService) SearchMemory(ctx context.Context, req *memory.SearchRequest) (*memory.SearchResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("memory: SearchRequest must not be nil")
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT event_id, author, timestamp, content, words
		FROM gnogent_memory_entries
		WHERE app_name = ? AND user_id = ?
		ORDER BY id ASC
	`, req.AppName, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to search memory: %w", err)
	}
	defer rows.Close()

	queryWords := gnogentExtractWords(req.Query)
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

		var keys []string
		_ = json.Unmarshal([]byte(wordsStr), &keys)
		wordMap := make(map[string]struct{}, len(keys))
		for _, k := range keys {
			wordMap[k] = struct{}{}
		}

		if gnogentCheckMapsIntersect(wordMap, queryWords) {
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

func gnogentCheckMapsIntersect(m1, m2 map[string]struct{}) bool {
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

func gnogentExtractWords(text string) map[string]struct{} {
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
