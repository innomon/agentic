# Implementation Plan: Upgrade Agentic to ADK-Go v2.8.0

## Phase 1: Dependency Upgrade & Initial Diagnostics
- [x] Task: Upgrade Go Dependency to ADK v2.8.0
    - [x] Run `go get google.golang.org/adk/v2@v2.8.0`
    - [x] Run `go mod tidy` and verify `go.mod`
- [x] Task: Initial Compilation Assessment
    - [x] Execute `go build ./...` to uncover breaking changes or API signature updates
    - [x] Catalog impacted packages and files

## Phase 2: Codebase Adaptation & API Fixes
- [x] Task: Update Component Registry and Workflow Engine
    - [x] Fix any compile issues or signature changes in `pkg/registry`
    - [x] Verify workflow DAG definitions and node/edge handlers
- [x] Task: Update AHP Protocol Bridge
    - [x] Verify and update `pkg/ahp` (runner streaming, tools, session adapters)
- [x] Task: Update Memory & Tool Integrations
    - [x] Audit `pkg/memory` and `pkg/hipporag` memory provider implementations against ADK v2.8.0
    - [x] Check MCP toolset and plugin integrations in `pkg/wasm`

## Phase 3: Configuration Path Audit & Verification
- [x] Task: Configuration & Path Audit
    - [x] Inspect all workflow definitions and YAML configs (`config/*.yaml`, `examples/**/*.yaml`)
    - [x] Ensure all workflow edge and agent references use relative paths compliant with ADK v2.8.0
- [x] Task: Test Suite Execution
    - [x] Run unit and package tests (`go test ./...`)
    - [x] Resolve any test failures or regressions
- [x] Task: Binary Build & CLI Sanity Verification
    - [x] Build main binary (`go build -o agentic .`)
    - [x] Verify CLI startup and flags (`./agentic -h`)
