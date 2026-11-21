package store

import (
	"encoding/binary"
	"math"
	"time"
)

// DDLStatements defines the SQLite schema for HippoRAG graph and document storage.
const DDLStatements = `
CREATE TABLE IF NOT EXISTS hr_passages (
    id TEXT PRIMARY KEY,
    content TEXT NOT NULL,
    metadata TEXT NOT NULL DEFAULT '{}',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS hr_entities (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    count INTEGER NOT NULL DEFAULT 1,
    embedding BLOB
);

CREATE TABLE IF NOT EXISTS hr_edges (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    source TEXT NOT NULL,
    target TEXT NOT NULL,
    relation TEXT NOT NULL,
    weight REAL NOT NULL DEFAULT 1.0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(source, target, relation)
);

CREATE TABLE IF NOT EXISTS hr_entity_passages (
    entity_name TEXT NOT NULL,
    passage_id TEXT NOT NULL,
    weight REAL NOT NULL DEFAULT 1.0,
    PRIMARY KEY (entity_name, passage_id)
);

CREATE INDEX IF NOT EXISTS idx_hr_edges_source ON hr_edges(source);
CREATE INDEX IF NOT EXISTS idx_hr_edges_target ON hr_edges(target);
CREATE INDEX IF NOT EXISTS idx_hr_edges_rel ON hr_edges(relation);
CREATE INDEX IF NOT EXISTS idx_hr_entity_passages_pid ON hr_entity_passages(passage_id);
CREATE INDEX IF NOT EXISTS idx_hr_entity_passages_ename ON hr_entity_passages(entity_name);
`

// Passage represents an indexed document or conversational turn chunk.
type Passage struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Metadata  string    `json:"metadata"`
	CreatedAt time.Time `json:"created_at"`
}

// Entity represents an extracted concept node in the HippoRAG Knowledge Graph.
type Entity struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Count     int       `json:"count"`
	Embedding []float32 `json:"-"`
}

// Edge represents a directed relation or bidirectional synonymy link between two entities.
type Edge struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	Relation  string    `json:"relation"`
	Weight    float64   `json:"weight"`
	CreatedAt time.Time `json:"created_at"`
}

// EntityPassage links an entity to the passage where it was extracted.
type EntityPassage struct {
	EntityName string  `json:"entity_name"`
	PassageID  string  `json:"passage_id"`
	Weight     float64 `json:"weight"`
}

// Float32SliceToBytes serializes a float32 slice into LittleEndian binary representation.
func Float32SliceToBytes(vec []float32) []byte {
	if len(vec) == 0 {
		return nil
	}
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

// BytesToFloat32Slice deserializes LittleEndian binary representation into a float32 slice.
func BytesToFloat32Slice(b []byte) []float32 {
	if len(b) < 4 || len(b)%4 != 0 {
		return nil
	}
	vec := make([]float32, len(b)/4)
	for i := range vec {
		bits := binary.LittleEndian.Uint32(b[i*4:])
		vec[i] = math.Float32frombits(bits)
	}
	return vec
}
