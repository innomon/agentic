# Specification: Upgrade Agentic to ADK-Go v2.8.0

## 1. Overview
Upgrade `agentic` from `google.golang.org/adk/v2 v2.3.0` to the latest `v2.8.0` release. Ensure end-to-end compatibility across core components: YAML config loader, workflow DAG engine, AHP bridge, MCP toolsets, and memory providers. Audit configurations to enforce relative path compliance introduced in ADK v2.8.0 breaking changes.

## 2. Functional Requirements
- **Dependency Bump**: Update `go.mod` and `go.sum` to `google.golang.org/adk/v2 v2.8.0` and execute `go mod tidy`.
- **API Compatibility Audit & Fixes**:
  - Audit and fix any compile breaks, signature updates, or deprecations in `pkg/registry`, `pkg/ahp`, `pkg/memory`, `pkg/hipporag`, `pkg/config`, and `main.go`.
  - Maintain compatibility with ADK-Go runner invocation, streaming, and tool resolution.
- **Config & Path Audit**:
  - Audit all example and default configs (`config/*.yaml`, `examples/**/*.yaml`) to verify no absolute `config_path` references exist in workflow edge definitions or agent references.
  - Verify compliance with the ADK v2.8.0 restriction on symlink-materialized config paths.
- **Verification & Build**:
  - Verify `go build ./...` and `go build -o agentic .` succeed cleanly.
  - Run package test suites to guarantee zero regression.

## 3. Non-Functional Requirements
- Maintain compliance with project workspace-relative path rules.
- Preserve existing handcrafted CLI / slash command registry without introducing third-party CLI frameworks.

## 4. Acceptance Criteria
- [x] `go.mod` reflects `google.golang.org/adk/v2 v2.8.0`.
- [x] `go build ./...` compiles cleanly with no errors.
- [x] `go test ./...` passes across all repository packages.
- [x] `agentic` binary builds and executes `./agentic --help` (or sublauncher flags) as expected.
- [x] Workflow and agent configs validate without path errors.

## 5. Out of Scope
- Rewriting third-party VM engines (e.g., GnoVM, QuickJS, Wazero).
- Unrelated feature additions or redesign of memory backends.
