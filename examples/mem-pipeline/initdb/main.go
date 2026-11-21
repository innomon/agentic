// Command initdb creates the agent_memories table and indexes
// required by the mem-pipeline example using sqlite-p2p.
//
// Usage:
//
//	go run examples/mem-pipeline/initdb/main.go [db_path]
package main

import (
	"fmt"
	"log"
	"os"

	"sqlite-p2p/pkg/p2p"
)

const defaultDBPath = "mem_pipeline.db"

const ddl = `
CREATE TABLE IF NOT EXISTS agent_memories (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    session_id TEXT,
    memory_type TEXT CHECK (memory_type IN ('episodic', 'semantic', 'procedural')),
    content TEXT NOT NULL,
    content_embedding BLOB,
    metadata TEXT DEFAULT '{}',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_mem_lookup
    ON agent_memories (user_id, memory_type);
`

func main() {
	dbPath := defaultDBPath
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}

	engine, err := p2p.OpenEngine(p2p.EngineOptions{
		DBPath:    dbPath,
		EnableWAL: true,
	})
	if err != nil {
		log.Fatalf("failed to open sqlite-p2p database: %v", err)
	}
	defer engine.Close()

	if _, err := engine.DB().Exec(ddl); err != nil {
		log.Fatalf("failed to execute schema: %v", err)
	}

	fmt.Println("✅ agent_memories table and indexes created successfully")
}
