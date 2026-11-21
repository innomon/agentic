package alwaysonmem

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/innomon/agentic/pkg/registry"
	"sqlite-p2p/pkg/p2p"
)

type Memory struct {
	ID           uint    `json:"id"`
	Source       string  `json:"source"`
	RawText      string  `json:"raw_text"`
	Summary      string  `json:"summary"`
	Entities     string  `json:"entities"`
	Topics       string  `json:"topics"`
	Connections  string  `json:"connections"`
	Importance   float64 `json:"importance"`
	CreatedAt    string  `json:"created_at"`
	Consolidated int     `json:"consolidated"`
}

type Consolidation struct {
	ID        uint   `json:"id"`
	SourceIDs string `json:"source_ids"`
	Summary   string `json:"summary"`
	Insight   string `json:"insight"`
	CreatedAt string `json:"created_at"`
}

type ProcessedFile struct {
	Path        string `json:"path"`
	ProcessedAt string `json:"processed_at"`
}

const alwaysOnMemDDL = `
CREATE TABLE IF NOT EXISTS memories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source TEXT DEFAULT '',
	raw_text TEXT NOT NULL,
	summary TEXT NOT NULL,
	entities TEXT DEFAULT '[]',
	topics TEXT DEFAULT '[]',
	connections TEXT DEFAULT '[]',
	importance REAL DEFAULT 0.5,
	created_at TEXT NOT NULL,
	consolidated INTEGER DEFAULT 0
);
CREATE TABLE IF NOT EXISTS consolidations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source_ids TEXT NOT NULL,
	summary TEXT NOT NULL,
	insight TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS processed_files (
	path TEXT PRIMARY KEY,
	processed_at TEXT NOT NULL
);
`

var (
	p2pEngine  *p2p.Engine
	dbInstance *sql.DB
	dbOnce     sync.Once
	dbMu       sync.Mutex
	dbErr      error
)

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

// GetDB returns the singleton sqlite-p2p database instance for memory storage.
func GetDB() (*sql.DB, error) {
	dbMu.Lock()
	defer dbMu.Unlock()

	dbOnce.Do(func() {
		dbPath := os.Getenv("MEMORY_DB")
		if dbPath == "" {
			dbPath = "memory.db"
		}
		if registry.BasePath != "" && !filepath.IsAbs(dbPath) {
			dbPath = filepath.Join(registry.BasePath, dbPath)
		}

		engine, err := p2p.OpenEngine(p2p.EngineOptions{
			DBPath:     dbPath,
			EnableWAL:  true,
			SwarmTopic: parseSwarmTopic(os.Getenv("MEMORY_SWARM_TOPIC")),
		})
		if err != nil {
			dbErr = fmt.Errorf("failed to open sqlite-p2p db at %s: %w", dbPath, err)
			return
		}

		if _, err := engine.DB().Exec(alwaysOnMemDDL); err != nil {
			_ = engine.Close()
			dbErr = fmt.Errorf("failed to initialize tables: %w", err)
			return
		}

		p2pEngine = engine
		dbInstance = engine.DB()
	})
	return dbInstance, dbErr
}

// SetDBPath sets the database path and resets the singleton guard for testing.
func SetDBPath(path string) {
	dbMu.Lock()
	defer dbMu.Unlock()
	if p2pEngine != nil {
		_ = p2pEngine.Close()
		p2pEngine = nil
	}
	dbInstance = nil
	dbErr = nil
	dbOnce = sync.Once{}
	_ = os.Setenv("MEMORY_DB", path)
}

func storeMemoryHandler(_ context.Context, args map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	rawText, _ := args["raw_text"].(string)
	summary, _ := args["summary"].(string)
	source, _ := args["source"].(string)

	var importance float64 = 0.5
	if v, ok := args["importance"].(float64); ok {
		importance = v
	} else if v, ok := args["importance"].(int); ok {
		importance = float64(v)
	}

	entitiesJSON := marshalSlice(args["entities"])
	topicsJSON := marshalSlice(args["topics"])
	now := time.Now().UTC().Format(time.RFC3339)

	res, err := db.Exec(`
		INSERT INTO memories (source, raw_text, summary, entities, topics, connections, importance, created_at, consolidated)
		VALUES (?, ?, ?, ?, ?, '[]', ?, ?, 0)
	`, source, rawText, summary, entitiesJSON, topicsJSON, importance, now)
	if err != nil {
		return nil, fmt.Errorf("failed to store memory: %w", err)
	}
	lastID, _ := res.LastInsertId()

	return map[string]any{
		"memory_id": uint(lastID),
		"status":    "stored",
		"summary":   summary,
	}, nil
}

func readAllMemoriesHandler(_ context.Context, _ map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`
		SELECT id, source, summary, entities, topics, importance, connections, created_at, consolidated
		FROM memories
		ORDER BY created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query memories: %w", err)
	}
	defer rows.Close()

	var memories []map[string]any
	for rows.Next() {
		var r Memory
		if err := rows.Scan(&r.ID, &r.Source, &r.Summary, &r.Entities, &r.Topics, &r.Importance, &r.Connections, &r.CreatedAt, &r.Consolidated); err != nil {
			return nil, err
		}
		memories = append(memories, map[string]any{
			"id":           r.ID,
			"source":       r.Source,
			"summary":      r.Summary,
			"entities":     unmarshalJSON(r.Entities),
			"topics":       unmarshalJSON(r.Topics),
			"importance":   r.Importance,
			"connections":  unmarshalJSON(r.Connections),
			"created_at":   r.CreatedAt,
			"consolidated": r.Consolidated == 1,
		})
	}

	return map[string]any{
		"memories": memories,
		"count":    len(memories),
	}, rows.Err()
}

func readUnconsolidatedMemoriesHandler(_ context.Context, _ map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`
		SELECT id, summary, entities, topics, importance, created_at
		FROM memories
		WHERE consolidated = 0
		ORDER BY created_at DESC
		LIMIT 10
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query unconsolidated memories: %w", err)
	}
	defer rows.Close()

	var memories []map[string]any
	for rows.Next() {
		var r Memory
		if err := rows.Scan(&r.ID, &r.Summary, &r.Entities, &r.Topics, &r.Importance, &r.CreatedAt); err != nil {
			return nil, err
		}
		memories = append(memories, map[string]any{
			"id":         r.ID,
			"summary":    r.Summary,
			"entities":   unmarshalJSON(r.Entities),
			"topics":     unmarshalJSON(r.Topics),
			"importance": r.Importance,
			"created_at": r.CreatedAt,
		})
	}

	return map[string]any{
		"memories": memories,
		"count":    len(memories),
	}, rows.Err()
}

func storeConsolidationHandler(_ context.Context, args map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	sourceIDs := parseIDList(args["source_ids"])
	summary, _ := args["summary"].(string)
	insight, _ := args["insight"].(string)

	sourceIDsJSON, _ := json.Marshal(sourceIDs)
	now := time.Now().UTC().Format(time.RFC3339)

	if _, err := db.Exec(`
		INSERT INTO consolidations (source_ids, summary, insight, created_at)
		VALUES (?, ?, ?, ?)
	`, string(sourceIDsJSON), summary, insight, now); err != nil {
		return nil, fmt.Errorf("failed to store consolidation: %w", err)
	}

	if rawConns, ok := args["connections"].([]any); ok {
		for _, c := range rawConns {
			if connMap, ok := c.(map[string]any); ok {
				fromID := getIntFromMap(connMap, "from_id")
				toID := getIntFromMap(connMap, "to_id")
				rel, _ := connMap["relationship"].(string)
				if fromID > 0 && toID > 0 {
					addConnection(db, uint(fromID), uint(toID), rel)
					addConnection(db, uint(toID), uint(fromID), rel)
				}
			}
		}
	} else if typedConns, ok := args["connections"].([]map[string]any); ok {
		for _, connMap := range typedConns {
			fromID := getIntFromMap(connMap, "from_id")
			toID := getIntFromMap(connMap, "to_id")
			rel, _ := connMap["relationship"].(string)
			if fromID > 0 && toID > 0 {
				addConnection(db, uint(fromID), uint(toID), rel)
				addConnection(db, uint(toID), uint(fromID), rel)
			}
		}
	}

	for _, sid := range sourceIDs {
		_, _ = db.Exec(`UPDATE memories SET consolidated = 1 WHERE id = ?`, sid)
	}

	return map[string]any{
		"status":             "consolidated",
		"memories_processed": len(sourceIDs),
		"insight":            insight,
	}, nil
}

func readConsolidationHistoryHandler(_ context.Context, _ map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`
		SELECT summary, insight, source_ids, created_at
		FROM consolidations
		ORDER BY created_at DESC
		LIMIT 10
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to read consolidations: %w", err)
	}
	defer rows.Close()

	var consolidations []map[string]any
	for rows.Next() {
		var r Consolidation
		if err := rows.Scan(&r.Summary, &r.Insight, &r.SourceIDs, &r.CreatedAt); err != nil {
			return nil, err
		}
		consolidations = append(consolidations, map[string]any{
			"summary":    r.Summary,
			"insight":    r.Insight,
			"source_ids": unmarshalJSON(r.SourceIDs),
			"created_at": r.CreatedAt,
		})
	}

	return map[string]any{
		"consolidations": consolidations,
		"count":          len(consolidations),
	}, rows.Err()
}

func getMemoryStatsHandler(_ context.Context, _ map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	var total int64
	var unconsolidated int64
	var consolidations int64

	_ = db.QueryRow(`SELECT COUNT(1) FROM memories`).Scan(&total)
	_ = db.QueryRow(`SELECT COUNT(1) FROM memories WHERE consolidated = 0`).Scan(&unconsolidated)
	_ = db.QueryRow(`SELECT COUNT(1) FROM consolidations`).Scan(&consolidations)

	return map[string]any{
		"total_memories": total,
		"unconsolidated": unconsolidated,
		"consolidations": consolidations,
	}, nil
}

func deleteMemoryHandler(_ context.Context, args map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	mid := getIntFromMap(args, "memory_id")
	if mid <= 0 {
		return nil, fmt.Errorf("missing or invalid 'memory_id'")
	}

	var count int64
	_ = db.QueryRow(`SELECT COUNT(1) FROM memories WHERE id = ?`, mid).Scan(&count)
	if count == 0 {
		return map[string]any{"status": "not_found", "memory_id": mid}, nil
	}

	_, _ = db.Exec(`DELETE FROM memories WHERE id = ?`, mid)
	return map[string]any{"status": "deleted", "memory_id": mid}, nil
}

func clearAllMemoriesHandler(_ context.Context, args map[string]any) (any, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}

	var memCount int64
	_ = db.QueryRow(`SELECT COUNT(1) FROM memories`).Scan(&memCount)

	_, _ = db.Exec("DELETE FROM memories")
	_, _ = db.Exec("DELETE FROM consolidations")
	_, _ = db.Exec("DELETE FROM processed_files")

	filesDeleted := 0
	if inboxPath, ok := args["inbox_path"].(string); ok && inboxPath != "" {
		if registry.BasePath != "" && !filepath.IsAbs(inboxPath) {
			inboxPath = filepath.Join(registry.BasePath, inboxPath)
		}
		entries, err := os.ReadDir(inboxPath)
		if err == nil {
			for _, e := range entries {
				if !strings.HasPrefix(e.Name(), ".") {
					_ = os.RemoveAll(filepath.Join(inboxPath, e.Name()))
					filesDeleted++
				}
			}
		}
	}

	return map[string]any{
		"status":           "cleared",
		"memories_deleted": memCount,
		"files_deleted":    filesDeleted,
	}, nil
}

// Helper utilities

func marshalSlice(v any) string {
	if v == nil {
		return "[]"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalJSON(s string) any {
	if s == "" {
		return []any{}
	}
	var res any
	if err := json.Unmarshal([]byte(s), &res); err != nil {
		return []any{}
	}
	return res
}

func parseIDList(v any) []uint {
	var ids []uint
	if v == nil {
		return ids
	}
	switch val := v.(type) {
	case []any:
		for _, item := range val {
			if id := toUint(item); id > 0 {
				ids = append(ids, id)
			}
		}
	case []uint:
		for _, item := range val {
			if item > 0 {
				ids = append(ids, item)
			}
		}
	case []int:
		for _, item := range val {
			if item > 0 {
				ids = append(ids, uint(item))
			}
		}
	case []float64:
		for _, item := range val {
			if item > 0 {
				ids = append(ids, uint(item))
			}
		}
	}
	return ids
}

func getIntFromMap(m map[string]any, key string) int {
	val, ok := m[key]
	if !ok || val == nil {
		return 0
	}
	return int(toUint(val))
}

func toUint(v any) uint {
	switch val := v.(type) {
	case float64:
		return uint(val)
	case int:
		return uint(val)
	case int64:
		return uint(val)
	case uint:
		return val
	case string:
		if u, err := strconv.ParseUint(val, 10, 64); err == nil {
			return uint(u)
		}
	}
	return 0
}

func addConnection(db *sql.DB, fromID, toID uint, relationship string) {
	var connStr string
	if err := db.QueryRow(`SELECT connections FROM memories WHERE id = ?`, fromID).Scan(&connStr); err != nil {
		return
	}
	var existing []map[string]any
	if connStr != "" {
		_ = json.Unmarshal([]byte(connStr), &existing)
	}
	existing = append(existing, map[string]any{
		"linked_to":    toID,
		"relationship": relationship,
	})
	b, _ := json.Marshal(existing)
	_, _ = db.Exec(`UPDATE memories SET connections = ? WHERE id = ?`, string(b), fromID)
}

func init() {
	registry.RegisterToolHandler("store_memory", storeMemoryHandler)
	registry.RegisterToolHandler("read_all_memories", readAllMemoriesHandler)
	registry.RegisterToolHandler("read_unconsolidated_memories", readUnconsolidatedMemoriesHandler)
	registry.RegisterToolHandler("store_consolidation", storeConsolidationHandler)
	registry.RegisterToolHandler("read_consolidation_history", readConsolidationHistoryHandler)
	registry.RegisterToolHandler("get_memory_stats", getMemoryStatsHandler)
	registry.RegisterToolHandler("delete_memory", deleteMemoryHandler)
	registry.RegisterToolHandler("clear_all_memories", clearAllMemoriesHandler)
}
