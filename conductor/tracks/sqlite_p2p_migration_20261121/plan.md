# Implementation Plan: Replace GORM and PostgreSQL with `sqlite-p2p`

## Phase 1: Core Memory & Session Providers (`pkg/memory`, `pkg/gnogent/storage`, `pkg/registry`)
- [x] Task: Refactor `pkg/memory/mem2db.go` to `sqlite-p2p`
    - [x] Replace GORM with `p2p.OpenEngine` / `*sql.DB` and native SQLite DDL/queries
    - [x] Update and run unit tests in `pkg/memory/mem2db_test.go`
- [x] Task: Refactor `pkg/gnogent/storage` Session & Memory Services to `sqlite-p2p`
    - [x] Replace GORM in `pkg/gnogent/storage/session_service.go`, `memory_service.go`, and `model.go` with `*sql.DB` / `sqlite-p2p`
    - [x] Add unit tests for `GnogentSessionService` and `GnogentMemoryService`
- [x] Task: Update Registry Session & Memory Providers (`pkg/registry`)
    - [x] Add P2P config fields (`DBPath`, `EnableWAL`, `SwarmTopic`, `SwarmPort`, `Bootstrap`) to `SessionConfig` in `pkg/registry/config.go`
    - [x] Update `pkg/registry/session_providers.go` and `pkg/registry/memory_providers.go` to use `sqlite-p2p` and register `database`, `sqlite-p2p`, and `gnogent` providers without `google.golang.org/adk/v2/session/database`

## Phase 2: UserDB, Routing, AlwaysOnMem & Gnogent (`pkg/userdb`, `pkg/routing`, `pkg/alwaysonmem`, `pkg/gnogent`, `pkg/gnovm`)
- [x] Task: Refactor `pkg/userdb` and `pkg/routing` to `sqlite-p2p`
    - [x] Replace GORM in `pkg/userdb/userdb.go` and `pkg/routing/tools.go` with `p2p.OpenEngine` / `*sql.DB`
    - [x] Add unit tests in `pkg/userdb/userdb_test.go`
- [x] Task: Refactor `pkg/alwaysonmem` to `sqlite-p2p`
    - [x] Replace GORM in `pkg/alwaysonmem/alwaysonmem.go` with `p2p.OpenEngine` / `*sql.DB`
    - [x] Verify existing tests in `pkg/alwaysonmem/alwaysonmem_test.go`
- [x] Task: Refactor `pkg/gnogent`, `pkg/gnovm/storage`, and `examples/mem-pipeline/initdb`
    - [x] Replace GORM in `pkg/gnogent/gnogent.go`, `pkg/gnogent/health/check.go`, `pkg/gnovm/storage/filesys.go`, `pkg/gnovm/storage/postgres_db.go`, and `examples/mem-pipeline/initdb/main.go` with `*sql.DB` / `sqlite-p2p`

## Phase 3: Dependency Cleanup, Config Audit & Verification
- [x] Task: Remove GORM and PostgreSQL Dependencies
    - [x] Verify zero `gorm.io` imports across the codebase
    - [x] Run `go mod tidy` and verify `gorm.io/*`, `jackc/pgx`, and `mattn/go-sqlite3` are removed from `go.mod`
- [x] Task: Full Build, Test & Documentation Update
    - [x] Run `go build ./...` and `go test ./...`
    - [x] Update `README.md`, `AGENTS.md`, and `conductor/tech-stack.md` to reflect pure-Go `sqlite-p2p` storage
