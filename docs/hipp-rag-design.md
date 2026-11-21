# HippoRAG Design & Architecture Options for Agentic

## Overview

This document captures the architectural evaluation, technical design, and implementation strategies for integrating the **[HippoRAG](https://github.com/osu-nlp-group/hipporag)** (Hippocampal Retrieval-Augmented Generation) framework into the `agentic` ADK-Go multi-agent framework.

If a persistent or decentralized database is required, storage is backed by **[sqlite-p2p](https://github.com/innomon/sqlite-p2p)** — a CGO-free, local-first, multi-master SQLite replication engine in Pure Go powered by the Pear/Holepunch P2P protocol stack (Hypercore, Hyperswarm DHT, and Autobase consensus).

---

## 1. HippoRAG Core Principles

HippoRAG models human long-term memory based on **Hippocampal Indexing Theory**, bridging the gap between fragmented vector search and computationally expensive iterative agent prompting (e.g. IRCoT):

1. **Neocortex (Feature Abstraction):** Handled by instruction-tuned LLMs performing OpenIE (Open Information Extraction) to extract named entities and relation triples `(subject, predicate, object)` from raw passages.
2. **Parahippocampal Cortex (Contextual & Semantic Linking):** Handled by dense embedding models (e.g. Gemini `text-embedding-004` or local GGUF models via `/pkg/ml`) computing phrase-level embeddings and adding bidirectional `SYNONYM` edges between entity nodes when cosine similarity $\ge \tau$.
3. **Hippocampus (Associative Indexing & Recall):** Handled by a Knowledge Graph (KG) and **Personalized PageRank (PPR)**. During query time:
   - Salient query entities are extracted.
   - Query entities are linked to graph seed nodes weighted by vector similarity, forming the personalization reset vector $\mathbf{p}$.
   - Personalized PageRank is computed over the graph via power iteration:
     $$\mathbf{r}^{(t+1)} = (1 - \alpha)\mathbf{p} + \alpha \mathbf{M} \mathbf{r}^{(t)}$$
     where $\mathbf{M}$ is the column-stochastic transition matrix and $\alpha$ is the damping factor (typically $0.85$).
   - Steady-state entity scores are pooled back to their linked textual passages (sum or max pooling), ranking multi-hop intersecting documents in a single traversal step.

---

## 2. Decentralized Storage with `sqlite-p2p`

[`sqlite-p2p`](https://github.com/innomon/sqlite-p2p) provides:
- **Pure Go & Zero-CGO**: Built with `modernc.org/sqlite`, compiling cleanly with `CGO_ENABLED=0` across Linux, macOS, and Windows.
- **Embedded Engine**: Direct embedding via `p2p.OpenEngine(p2p.EngineOptions{ DBPath, EnableWAL, SwarmTopic, ... })`.
- **Decentralized Synchronization**: Automatic changeset capture, append-only Hypercore feeds, Autobase multi-writer consensus, and Hyperswarm DHT peer discovery over 32-byte swarm topics.
- **Underlying SQL Database**: Exposes `engine.DB()` (`*sql.DB`) for relational graph and passage schema execution.

### Relational Graph Schema
```sql
-- Passages / Documents
CREATE TABLE IF NOT EXISTS hr_passages (
    id TEXT PRIMARY KEY,
    content TEXT NOT NULL,
    metadata TEXT CHECK(metadata IS NULL OR json_valid(metadata)),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Entity Nodes & Precomputed Vector Embeddings
CREATE TABLE IF NOT EXISTS hr_entities (
    id TEXT PRIMARY KEY,       -- Normalized entity phrase
    embedding BLOB,            -- Float32 binary vector slice for seed matching
    frequency INTEGER DEFAULT 1
);

-- Knowledge Graph Edges (Triples + Synonymy)
CREATE TABLE IF NOT EXISTS hr_edges (
    source_entity TEXT NOT NULL,
    target_entity TEXT NOT NULL,
    relation TEXT NOT NULL,    -- Extracted predicate or 'SYNONYM'
    weight REAL DEFAULT 1.0,
    PRIMARY KEY (source_entity, target_entity, relation)
);

-- Bipartite Entity <-> Passage Mapping
CREATE TABLE IF NOT EXISTS hr_entity_passages (
    entity_id TEXT NOT NULL,
    passage_id TEXT NOT NULL,
    PRIMARY KEY (entity_id, passage_id)
);
```

---

## 3. Options Considered

```mermaid
flowchart TD
    subgraph Opt1 ["Option 1: Memory Provider"]
        M1["memory.Service"] --> M2["AddSessionToMemory()"]
        M1 --> M3["SearchMemory()"]
        M3 --> KG1[("sqlite-p2p KG")]
    end

    subgraph Opt2 ["Option 2: Toolset"]
        T1["tool.Tool"] --> T2["hipporag_query"]
        T1 --> T3["hipporag_index"]
        T2 --> KG2[("sqlite-p2p KG")]
    end

    subgraph Opt3 ["Option 3: Workflow DAG"]
        W1["Query Entity Agent"] --> W2["PPR Traversal Tool"]
        W2 --> W3["Synthesis Agent"]
        W2 --> KG3[("sqlite-p2p KG")]
    end

    subgraph Opt4 ["Option 4: Layered Architecture (Selected)"]
        CORE["Core Engine (/pkg/hipporag)"]
        CORE <--> P2P[("sqlite-p2p Engine")]
        CORE --> ADK_MEM["ADK memory.Service"]
        CORE --> ADK_TOOL["ADK tool.Tool"]
        CORE --> P2P_SYNC["Hyperswarm DHT Topic Sync"]
    end
```

---

### Option 1: Native ADK Memory Service Provider (`memory.provider: hipporag`)

Implement HippoRAG as an ADK `memory.Service` registered via `registry.RegisterProvider("memory", "hipporag", ...)` in `/pkg/registry/memory_providers.go`.

```yaml
memory:
  provider: hipporag
  db_path: data/hipporag.db
  swarm_topic: "0123456789abcdef0123456789abcdef"
  damping_factor: 0.85
  synonymy_threshold: 0.80
```

* **Pros:**
  - **Transparent Agent Integration:** Zero prompt changes required; all standard ADK LLM agents automatically gain long-term associative memory across sessions.
  - **Standard ADK Lifecycle:** Seamlessly participates in session ingestion, search, and compaction hooks.
  - **P2P Swarm Sync:** Multi-agent instances replicate associative memory graphs automatically over Hyperswarm topics.
* **Cons:**
  - **Opaque Query Control:** `memory.SearchRequest` only accepts text queries; agents cannot tune PPR restart weights, inspect intermediate graph paths, or request explanation subgraphs.
  - **Session Ingestion Overhead:** Running LLM OpenIE on every conversational turn adds latency to session persistence.

---

### Option 2: Specialized Agent Toolset (`tools: type: hipporag`)

Implement HippoRAG as an explicit ADK tool type registered via `registry.RegisterToolType("hipporag", ...)` in `/pkg/registry/tools.go`.

```yaml
tools:
  associative_kb:
    type: hipporag
    db_path: data/hipporag.db
    swarm_topic: "0123456789abcdef0123456789abcdef"
    actions: [query, index_document, inspect_subgraph]

agents:
  ResearchAgent:
    model: gemini-2.0-flash
    tools: [associative_kb]
```

* **Pros:**
  - **Deliberate Agent Invocation:** Agents explicitly decide when multi-hop associative retrieval is needed vs. standard in-context reasoning.
  - **High Explainability:** The tool returns both scored passages and high-salience entity graph paths, allowing the agent to articulate its multi-hop deduction.
  - **Selective Ingestion:** Documents, schemas, and tool outputs can be selectively indexed without cluttering conversational history.
* **Cons:**
  - **Requires Extra Turn:** Consumes an additional LLM turn to formulate tool invocation arguments.
  - **Passive:** Does not automatically activate on conversational turns unless prompted.

---

### Option 3: Dedicated Workflow DAG Agent (`type: workflow`)

Implement HippoRAG as a modular Directed Acyclic Graph (DAG) workflow using ADK 2.0 graph workflow agents.

```yaml
agents:
  HippoRAGPipeline:
    type: workflow
    nodes:
      - name: entity_extractor
        agent: QueryEntityAgent
      - name: ppr_retriever
        tool: ppr_graph_search
      - name: answer_synthesizer
        agent: SynthesisAgent
    edges:
      - from: START
        to: entity_extractor
      - from: entity_extractor
        to: ppr_retriever
      - from: ppr_retriever
        to: answer_synthesizer
```

* **Pros:**
  - **Optimal Token Efficiency:** Isolates extraction to fast/cheap models, keeps PPR traversal strictly in Go, and uses synthesis agents solely for final formatting.
  - **Deterministic Pipeline:** Zero agent hallucination during graph traversal.
  - **Faithful to Original Paper:** Mirrors the separation of concerns of the original Python reference architecture.
* **Cons:**
  - **Rigid Topology:** Lacks flexibility for conversational agents needing open-ended multi-turn tool use.
  - **Higher Configuration Boilerplate:** Requires multiple agent nodes and edge route declarations.

---

### Option 4: Layered Architecture (Selected)

Implement a core engine package `/pkg/hipporag` built directly on `sqlite-p2p`, and expose **both** an ADK Memory Service provider and an ADK Tool adapter.

```
pkg/hipporag/
├── engine.go          # Core HippoRAG orchestrator (Index, Query, BuildSynonymy)
├── store/
│   ├── schema.go      # SQLite DDL for passages, entities, edges, bipartite maps
│   └── store.go       # sqlite-p2p wrapper (p2p.OpenEngine, WAL, crypto, CRUD)
├── ppr/
│   ├── graph.go       # In-memory sparse adjacency matrix & node indexing
│   └── ppr.go         # Pure Go Personalized PageRank (Power Iteration, Damping)
├── openie/
│   ├── extract.go     # LLM OpenIE triple and entity extraction prompts & parsers
│   └── synonymy.go    # Cosine similarity thresholding for synonymy edges
├── provider.go        # adkmemory.Service adapter (AddSessionToMemory, SearchMemory)
└── tool.go            # tool.Tool adapter (hipporag_query, hipporag_index)
```

* **Pros:**
  - **Unified Implementation:** Single pure-Go PPR and `sqlite-p2p` graph engine powers automated background memory and explicit agent tool-calling without code duplication.
  - **Maximum Versatility:** Operators choose whether an agent uses HippoRAG as background memory (`memory: provider: hipporag`), explicit research tools (`tools: [associative_kb]`), or both.
  - **Decentralized Multi-Master Swarm:** Multi-agent swarms share and sync hippocampal memory over Hyperswarm topics out of the box.
* **Cons:**
  - Requires maintaining both interface adapters (`adkmemory.Service` and `tool.Tool`).

---

## 4. Comparison Matrix

| Evaluation Criteria | Option 1: Memory Provider | Option 2: Toolset | Option 3: Workflow DAG | Option 4: Layered (Selected) |
|---|---|---|---|---|
| **Primary Interaction** | Automatic memory recall | Agent-driven tool call | Deterministic DAG pipeline | Dual: Automatic and/or Tool |
| **Agent Autonomy** | Background / Implicit | High (Agent decides) | Low (Fixed route) | Maximum |
| **Explainability** | Low (Text passages only) | High (Passages + Paths) | High (Step-by-step) | High (In Tool mode) |
| **P2P Swarm Replication** | Yes (`sqlite-p2p`) | Yes (`sqlite-p2p`) | Yes (`sqlite-p2p`) | Yes (`sqlite-p2p`) |
| **Code Reuse** | Specific to memory | Specific to tools | Specific to DAG | 100% Shared Core Engine |
| **Implementation Effort** | Medium | Low | Medium | Medium-High |

---

## 5. Implementation Roadmap & Conductor Track

This design is tracked and implemented via Conductor:
- **Track ID:** `hipporag_p2p_20261114`
- **Context:** `/conductor/tracks/hipporag_p2p_20261114/index.md`
- **Specification:** `/conductor/tracks/hipporag_p2p_20261114/spec.md`
- **Implementation Plan:** `/conductor/tracks/hipporag_p2p_20261114/plan.md`
- **Track Registry:** `/conductor/tracks.md`
