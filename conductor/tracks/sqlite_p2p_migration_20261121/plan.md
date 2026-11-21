# Implementation Plan: Replace GORM and PostgreSQL with `sqlite-p2p`

## Phase 1: Core Memory & Session Providers (`pkg/memory`, `pkg/gnogent/storage`, `pkg/registry`)
- [ ] Task: Refactor `pkg/memory/mem2db.go` to `sqlite-p2p`
    - [ ] Replace GORM with `p2p.OpenEngine` / `*sql.DB` and native SQLite DDL/queries
    - [ ] Update and run unit tests in `pkg/memory/mem2db_test.go`
- [ ] Task: Refactor `pkg/gnogent/storage` Session & Memory Services to `sqlite-p2p`
    - [ ] Replace GORM in `pkg/gnogent/storage/session_service.go`, `memory_service.go`, and `model.go` with `*sql.DB` / `sqlite-p2p`
    - [ ] Add unit tests for `GnogentSessionService` and `GnogentMemoryService`
- [ ] Task: Update Registry Session & Memory Providers (`pkg/registry`)
    - [ ] Add P2P config fields (`DBPath`, `EnableWAL`, `SwarmTopic`, `SwarmPort`, `Bootstrap`) to `SessionConfig` in `pkg/registry/config.go`
    - [ ] Update `pkg/registry/session_providers.go` and `pkg/registry/memory_providers.go` to use `sqlite-p2p` and register `database`, `sqlite-p2p`, and `gnogent` providers without `google.golang.org/adk/v2/session/database`

## Phase 2: UserDB, Routing, AlwaysOnMem & Gnogent (`pkg/userdb`, `pkg/routing`, `pkg/alwaysonmem`, `pkg/gnogent`, `pkg/gnovm`)
- [ ] Task: Refactor `pkg/userdb` and `pkg/routing` to `sqlite-p2p`
    - [ ] Replace GORM in `pkg/userdb/userdb.go` and `pkg/routing/tools.go` with `p2p.OpenEngine` / `*sql.DB`
    - [ ] Add unit tests in `pkg/userdb/userdb_test.go`
- [ ] Task: Refactor `pkg/alwaysonmem` to `sqlite-p2p`
    - [ ] Replace GORM in `pkg/alwaysonmem/alwaysonmem.go` with `p2p.OpenEngine` / `*sql.DB`
    - [ ] Verify existing tests in `pkg/alwaysonmem/alwaysonmem_test.go`
- [ ] Task: Refactor `pkg/gnogent`, `pkg/gnovm/storage`, and `examples/mem-pipeline/initdb`
    - [ ] Replace GORM in `pkg/gnogent/gnogent.go`, `pkg/gnogent/health/check.go`, `pkg/gnovm/storage/filesys.go`, `pkg/gnovm/storage/postgres_db.go`, and `examples/mem-pipeline/initdb/main.go` with `*sql.DB` / `sqlite-p2p`

## Phase 3: Dependency Cleanup, Config Audit & Verification
- [ ] Task: Remove GORM and PostgreSQL Dependencies
    - [ ] Verify zero `gorm.io` imports across the codebase
    - [ ] Run `go mod tidy` and verify `gorm.io/*`, `jackc/pgx`, and `mattn/go-sqlite3` are removed from `go.mod`
- [ ] Task: Full Build, Test & Documentation Update
    - [ ] Run `go build ./...` and `go test ./...`
    - [ ] Update `README.md`, `AGENTS.md`, and `conductor/tech-stack.md` to reflect pure-Go `sqlite-p2p` storage
