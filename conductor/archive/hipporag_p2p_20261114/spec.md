# Specification: HippoRAG Associative Memory & Retrieval with sqlite-p2p

## Overview
Implement the [HippoRAG](https://github.com/osu-nlp-group/hipporag) neurobiologically-inspired Retrieval-Augmented Generation framework in the `agentic` ADK-Go multi-agent framework, using [sqlite-p2p](https://github.com/innomon/sqlite-p2p) as the decentralized, local-first, peer-to-peer replicated graph and document store.

This track implements **Option 4 (Layered Architecture)**, providing a unified core engine (`/pkg/hipporag`) that simultaneously exposes:
1. **ADK Memory Provider (`memory: provider: hipporag`)**: Long-term associative memory service implementing `google.golang.org/adk/v2/memory.Service` for automatic multi-hop recall across agent sessions.
2. **ADK Tool Adapter (`tools: type: hipporag`)**: Explicit agent-callable toolset (`hipporag_query`, `hipporag_index`) enabling agents to execute deliberate graph exploration, retrieve intersecting multi-hop evidence, and explain associative reasoning paths.
3. **P2P Swarm Synchronization**: Decentralized multi-master synchronization of knowledge graphs and passages across distributed agent clusters via `sqlite-p2p`'s Hyperswarm DHT and Autobase consensus over 32-byte swarm topics.

---

## Background & Principles

HippoRAG models human long-term memory based on Hippocampal Indexing Theory:
- **Neocortex (Pattern Extraction):** LLMs extract open-domain information extraction (OpenIE) triples `(subject, predicate, object)` and query entities.
- **Parahippocampal Regions (Concept Linking):** Dense embedding models encode entities into vector space and bridge conceptual gaps via synonymy edges (cosine similarity $\ge \tau$).
- **Hippocampus (Associative Indexing & Recall):** A Knowledge Graph (KG) coupled with **Personalized PageRank (PPR)** drives spreading activation from query seed nodes across multi-hop graph intersections in a single traversal, eliminating iterative LLM loops and community summary pre-computation.

---

## Proposed Architecture

```
agentic/
├── pkg/
│   └── hipporag/
│       ├── engine.go          # Core HippoRAG orchestrator (Index, Query, BuildSynonymy)
│       ├── store/
│       │   ├── schema.go      # SQLite DDL for passages, entities, edges, bipartite mappings
│       │   └── store.go       # sqlite-p2p wrapper (p2p.OpenEngine, WAL, crypto, CRUD)
│       ├── ppr/
│       │   ├── graph.go       # Sparse adjacency matrix & node indexing
│       │   └── ppr.go         # Pure Go Personalized PageRank (Power Iteration, Damping)
│       ├── openie/
│       │   ├── extract.go     # LLM OpenIE triple and entity extraction prompts & parsers
│       │   └── synonymy.go    # Cosine similarity thresholding for synonymy edges
│       ├── provider.go        # adkmemory.Service adapter (AddSessionToMemory, SearchMemory)
│       └── tool.go            # tool.Tool adapter (hipporag_query, hipporag_index)
├── examples/
│   └── hipporag/
│       ├── config.yaml        # Example configuration showcasing HippoRAG memory and tool
│       └── README.md          # Setup and testing instructions
```

---

## Detailed Components

### 1. Storage Layer (`/pkg/hipporag/store`)
Built on `sqlite-p2p/pkg/p2p` (Pure Go, `modernc.org/sqlite`, `CGO_ENABLED=0`):
- `hr_passages`: Stores raw document/session passages and metadata.
- `hr_entities`: Normalized entity strings, frequency counts, and dense vector embeddings (`BLOB` as `[]float32`).
- `hr_edges`: Triples `(source, target, relation, weight)` representing extracted OpenIE relations and computed `SYNONYM` edges.
- `hr_entity_passages`: Bipartite index mapping entity nodes to the passages in which they appear.
- **P2P Swarm Integration**: When `swarm_topic` is supplied in the config, initializes `p2p.OpenEngine` with Hyperswarm discovery and Autobase replication.

### 2. Personalized PageRank Engine (`/pkg/hipporag/ppr`)
- Pure Go implementation with zero external C/Python dependencies.
- Represents the KG as a memory-efficient sparse adjacency matrix (CSR or adjacency map).
- Executes power iteration:
  $$\mathbf{r}^{(t+1)} = (1 - \alpha)\mathbf{p} + \alpha \mathbf{M} \mathbf{r}^{(t)}$$
  where $\mathbf{p}$ is the normalized personalization vector derived from query entity seed similarities, $\mathbf{M}$ is the column-stochastic transition matrix, and $\alpha$ is the damping factor (default $0.85$).
- Iterates until $L_1$ convergence ($\|\mathbf{r}^{(t+1)} - \mathbf{r}^{(t)}\|_1 < \epsilon$) or maximum iterations (default 50).
- Aggregates steady-state node scores to passages via sum/max pooling over `hr_entity_passages`.

### 3. OpenIE & Synonymy (`/pkg/hipporag/openie`)
- **Extraction**: Structured JSON prompting against configured LLM to extract entities and relation triples from raw text.
- **Embeddings**: Uses configured model (`gemini` embedding or local GGUF via `/pkg/ml`) to generate entity embeddings.
- **Synonymy Linking**: Identifies entity pairs with cosine similarity $\ge \tau$ (e.g. $0.80$) and creates bidirectional `SYNONYM` edges.

### 4. ADK Memory Provider (`/pkg/hipporag/provider.go`)
- Implements `google.golang.org/adk/v2/memory.Service`.
- Registered via `registry.RegisterProvider("memory", "hipporag", ...)` in `/pkg/registry/memory_providers.go`.
- `AddSessionToMemory(ctx, curSession)`: Extracts entities/triples from LLM turns and updates the `sqlite-p2p` graph.
- `SearchMemory(ctx, req)`: Extracts query entities from `req.Query`, runs PPR, and formats top-ranked passages into `memory.SearchResponse`.

### 5. ADK Tool Adapter (`/pkg/hipporag/tool.go`)
- Implements `google.golang.org/adk/v2/tool.Tool`.
- Registered via `registry.RegisterToolType("hipporag", ...)` in `/pkg/registry/tools.go`.
- Exposes callable functions:
  - `hipporag_query`: Executes associative search, returning scored passages and high-salience entity paths for explainability.
  - `hipporag_index`: Manually indexes documents or text passages into the hippocampal graph.

---

## Functional Requirements
1. **Zero CGO**: Entire engine must compile and run with `CGO_ENABLED=0` across Linux, macOS, and Windows.
2. **Multi-Hop Traversal**: Resolves indirect relationships across separate documents in a single PPR step.
3. **P2P Replicated Storage**: Knowledge graph updates must automatically replicate across nodes when a 32-byte `swarm_topic` is configured.
4. **Config-Driven**: Fully configurable via YAML under `memory:` and `tools:`.
5. **Explainability**: Query tool outputs the connecting entity graph paths to justify retrieved results.

---

## Acceptance Criteria
- [ ] Clean Go implementation in `/pkg/hipporag` compiling cleanly with `go build ./...`.
- [ ] Unit tests for sparse Personalized PageRank verifying mathematical convergence and damping.
- [ ] Storage tests verifying SQLite table creation, entity insertion, and edge creation using `sqlite-p2p`.
- [ ] End-to-end integration test verifying multi-hop retrieval on a multi-document corpus.
- [ ] Memory provider registered and verified via `memory: provider: hipporag`.
- [ ] Tool registered and verified via `tools: my_tool: type: hipporag`.
- [ ] Example configuration and documentation updated in `/examples/hipporag/` and `/AGENTS.md`.
