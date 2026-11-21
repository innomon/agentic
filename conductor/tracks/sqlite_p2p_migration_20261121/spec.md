# Specification: Replace GORM and PostgreSQL with `sqlite-p2p`

## 1. Overview
Remove GORM (`gorm.io/gorm`, `gorm.io/driver/sqlite`, `gorm.io/driver/postgres`) and PostgreSQL dependencies across the entire `agentic` repository, replacing all relational storage layers with pure-Go `sqlite-p2p` (`p2p.OpenEngine` / `*sql.DB`). This eliminates CGO (`github.com/mattn/go-sqlite3`), unifies persistence on pure-Go SQLite (`modernc.org/sqlite`), and enables optional peer-to-peer Hyperswarm replication across sessions, memories, user profiles, and GnoVM state.

## 2. Functional Requirements
- **Unified `sqlite-p2p` Connection & P2P Config**:
  - Support `db_path` (with fallback to `dsn`, defaulting to `:memory:`), `enable_wal`, `swarm_topic`, `swarm_port`, and `bootstrap` across `session`, `memory`, `userdb`, and `gnogent` configurations.
  - Retain legacy YAML fields (`dsn`, `driver`, `auto_migrate`) as no-op/fallback fields so existing YAML configurations continue to parse without errors.
- **Database Memory Service (`pkg/memory`)**:
  - Refactor `DatabaseMemoryService` in `pkg/memory/mem2db.go` to use `sqlite-p2p` (`*p2p.Engine` and `*sql.DB`) with native SQL DDL and queries.
  - Preserve `memory.Service` and ADK v2.8.0 `memory.EventAdder` (`AddEventsToMemory`) implementations and `io.Closer` lifecycle management.
- **Session & Memory Providers (`pkg/registry`, `pkg/gnogent/storage`)**:
  - Refactor `pkg/gnogent/storage/session_service.go` and `pkg/gnogent/storage/memory_service.go` from GORM to `sqlite-p2p` (`*sql.DB`).
  - Consolidate `database`, `sqlite-p2p`, and `gnogent` session and memory providers in `pkg/registry/session_providers.go` and `pkg/registry/memory_providers.go` to use the pure-Go `sqlite-p2p`-backed services, removing `google.golang.org/adk/v2/session/database`.
- **UserDB & Routing (`pkg/userdb`, `pkg/routing`)**:
  - Refactor `pkg/userdb/userdb.go` and `pkg/routing/tools.go` to use `sqlite-p2p` (`*sql.DB`) instead of GORM.
- **Always-On Memory (`pkg/alwaysonmem`)**:
  - Refactor `pkg/alwaysonmem/alwaysonmem.go` to use `sqlite-p2p` (`*sql.DB`) instead of GORM.
- **GnoVM & Gnogent (`pkg/gnogent`, `pkg/gnovm/storage`, `examples/mem-pipeline/initdb`)**:
  - Refactor `pkg/gnogent/gnogent.go`, `pkg/gnogent/health/check.go`, `pkg/gnogent/storage/model.go`, `pkg/gnovm/storage/filesys.go`, `pkg/gnovm/storage/postgres_db.go`, and `examples/mem-pipeline/initdb/main.go` to use `sqlite-p2p` / `*sql.DB`.
- **Dependency Cleanup (`go.mod`)**:
  - Run `go mod tidy` and verify that `gorm.io/*`, `github.com/jackc/pgx/v5`, and `github.com/mattn/go-sqlite3` are completely removed from `go.mod`.

## 3. Non-Functional Requirements
- Zero CGO requirement for SQLite storage (`modernc.org/sqlite` via `sqlite-p2p`).
- Full backward compatibility with existing YAML configs and unit tests.
- Workspace-relative paths for all file and documentation references.

## 4. Acceptance Criteria
- [ ] Zero imports of `gorm.io/*` anywhere in the codebase.
- [ ] `go.mod` no longer requires `gorm.io/gorm`, `gorm.io/driver/postgres`, `gorm.io/driver/sqlite`, or `github.com/mattn/go-sqlite3`.
- [ ] `go build ./...` and `go test ./...` pass across all packages.
- [ ] Session, Memory, UserDB, AlwaysOnMem, and Gnogent services function with `sqlite-p2p` and support optional P2P replication config parameters.

## 5. Out of Scope
- Modifying external MCP servers or non-database packages (`pkg/wasm`, `pkg/ml`, `pkg/ahp`).
