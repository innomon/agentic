# Implementation Plan: Upgrade Agentic to ADK-Go v2.8.0

## Phase 1: Dependency Upgrade & Initial Diagnostics
- [ ] Task: Upgrade Go Dependency to ADK v2.8.0
    - [ ] Run `go get google.golang.org/adk/v2@v2.8.0`
    - [ ] Run `go mod tidy` and verify `go.mod`
- [ ] Task: Initial Compilation Assessment
    - [ ] Execute `go build ./...` to uncover breaking changes or API signature updates
    - [ ] Catalog impacted packages and files

## Phase 2: Codebase Adaptation & API Fixes
- [ ] Task: Update Component Registry and Workflow Engine
    - [ ] Fix any compile issues or signature changes in `pkg/registry`
    - [ ] Verify workflow DAG definitions and node/edge handlers
- [ ] Task: Update AHP Protocol Bridge
    - [ ] Verify and update `pkg/ahp` (runner streaming, tools, session adapters)
- [ ] Task: Update Memory & Tool Integrations
    - [ ] Audit `pkg/memory` and `pkg/hipporag` memory provider implementations against ADK v2.8.0
    - [ ] Check MCP toolset and plugin integrations in `pkg/wasm`

## Phase 3: Configuration Path Audit & Verification
- [ ] Task: Configuration & Path Audit
    - [ ] Inspect all workflow definitions and YAML configs (`config/*.yaml`, `examples/**/*.yaml`)
    - [ ] Ensure all workflow edge and agent references use relative paths compliant with ADK v2.8.0
- [ ] Task: Test Suite Execution
    - [ ] Run unit and package tests (`go test ./...`)
    - [ ] Resolve any test failures or regressions
- [ ] Task: Binary Build & CLI Sanity Verification
    - [ ] Build main binary (`go build -o agentic .`)
    - [ ] Verify CLI startup and flags (`./agentic -h`)
