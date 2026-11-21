# Implementation Plan: HippoRAG Associative Memory & Retrieval with sqlite-p2p

Implement the HippoRAG associative retrieval and memory framework backed by `sqlite-p2p` in `agentic`, exposing both an ADK `memory.Service` provider and an ADK `tool.Tool` adapter.

## Phase 1: Storage Layer & Pure-Go Personalized PageRank Engine
- [x] Task: Implement HippoRAG Storage Layer with sqlite-p2p (`/pkg/hipporag/store/`)
    - [x] Define SQLite DDL schema for passages, entities, relation edges, and entity-passage bipartite maps (`/pkg/hipporag/store/schema.go`)
    - [x] Implement `Store` wrapping `sqlite-p2p/pkg/p2p` with transaction-safe CRUD operations, WAL mode, and optional Hyperswarm topic synchronization (`/pkg/hipporag/store/store.go`)
    - [x] Add unit tests for database initialization, entity insertion, and edge queries using `sqlite-p2p` (`/pkg/hipporag/store/store_test.go`)
- [x] Task: Implement Pure-Go Personalized PageRank Algorithm (`/pkg/hipporag/ppr/`)
    - [x] Build in-memory sparse graph representation (adjacency list / CSR matrix) loaded from `Store` (`/pkg/hipporag/ppr/graph.go`)
    - [x] Implement Personalized PageRank power iteration with configurable damping factor ($\alpha$), personalization vector ($\mathbf{p}$), and convergence threshold ($\epsilon$) (`/pkg/hipporag/ppr/ppr.go`)
    - [x] Implement passage scoring by aggregating node PageRank scores via entity-passage bipartite mapping
    - [x] Add unit tests verifying PPR mathematical convergence, probability conservation, and multi-hop node salience (`/pkg/hipporag/ppr/ppr_test.go`)
- [x] Task: Conductor - User Manual Verification 'Storage Layer & Pure-Go Personalized PageRank Engine' (Protocol in workflow.md)

## Phase 2: OpenIE Extraction & Synonymy Graph Construction
- [x] Task: Implement OpenIE Entity & Relation Extraction (`/pkg/hipporag/openie/`)
    - [x] Create structured extraction prompts and JSON parsers for entity and `(subject, predicate, object)` triple extraction using ADK LLMs (`/pkg/hipporag/openie/extract.go`)
    - [x] Implement query entity extractor for isolating seed concepts from incoming user questions
    - [x] Add unit tests for extraction prompt formatting and structured response parsing
- [x] Task: Implement Embedding & Synonymy Linking (`/pkg/hipporag/openie/synonymy.go`)
    - [x] Implement vector cosine similarity calculation over entity embeddings
    - [x] Implement synonymy edge generator connecting entity pairs meeting or exceeding cosine similarity threshold $\tau$
    - [x] Implement seed node matcher computing query entity similarities to initialize PPR reset vector $\mathbf{p}$
    - [x] Add unit tests for vector similarity, seed weighting, and synonymy graph augmentation
- [x] Task: Conductor - User Manual Verification 'OpenIE Extraction & Synonymy Graph Construction' (Protocol in workflow.md)

## Phase 3: Core Engine Orchestrator & ADK Interfaces
- [x] Task: Implement Core HippoRAG Engine (`/pkg/hipporag/engine.go`)
    - [x] Orchestrate document indexing pipeline: Passage Storage $\to$ OpenIE Extraction $\to$ Entity Embedding $\to$ Synonymy Edge Insertion $\to$ Graph Persistence
    - [x] Orchestrate multi-hop retrieval pipeline: Query Entity Extraction $\to$ Seed Matching $\to$ PPR Spreading Activation $\to$ Passage Score Aggregation $\to$ Path Explanation
    - [x] Add unit and integration tests for indexing and end-to-end multi-hop retrieval (`/pkg/hipporag/engine_test.go`)
- [x] Task: Implement ADK Memory Service Provider (`/pkg/hipporag/provider.go`)
    - [x] Implement `google.golang.org/adk/v2/memory.Service` interface (`AddSessionToMemory`, `SearchMemory`)
    - [x] Register provider in `/pkg/registry/memory_providers.go` under `memory.provider: hipporag`
    - [x] Add unit tests for memory ingestion and associative recall via ADK memory interface
- [x] Task: Implement ADK Tool Adapter (`/pkg/hipporag/tool.go`)
    - [x] Implement `google.golang.org/adk/v2/tool.Tool` exposing `hipporag_query` and `hipporag_index`
    - [x] Register tool type in `/pkg/registry/tools.go` under `tools: type: hipporag`
    - [x] Add unit tests for tool invocation, parameter validation, and result formatting
- [x] Task: Conductor - User Manual Verification 'Core Engine Orchestrator & ADK Interfaces' (Protocol in workflow.md)

## Phase 4: P2P Swarm Replication, Examples, and Documentation
- [x] Task: Integrate P2P Swarm Synchronization with sqlite-p2p
    - [x] Support configuring `swarm_topic` in YAML config for multi-node P2P synchronization
    - [x] Write integration test verifying multi-node graph replication across two distinct `sqlite-p2p` engines
- [x] Task: Create Example Configuration & Documentation
    - [x] Create `/examples/hipporag/config.yaml` with dual memory and tool configurations
    - [x] Create `/examples/hipporag/README.md` with multi-hop test queries and walkthrough
    - [x] Update `/AGENTS.md` and `/README.md` with HippoRAG configuration schemas and capabilities
- [x] Task: Conductor - User Manual Verification 'P2P Swarm Replication, Examples, and Documentation' (Protocol in workflow.md)
