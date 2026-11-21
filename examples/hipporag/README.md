# HippoRAG: Neurobiologically-Inspired Associative Memory & Multi-Hop Retrieval

This example demonstrates the integration of **HippoRAG** into the `agentic` ADK-Go multi-agent framework, using **`sqlite-p2p`** as a decentralized, peer-to-peer replicated graph and document store.

---

## Background & Architecture

HippoRAG models human long-term memory inspired by Hippocampal Indexing Theory:
1. **Neocortex (Pattern Extraction):** Extracts Open Information Extraction (OpenIE) triples `(subject, predicate, object)` and query concepts from text.
2. **Parahippocampal Regions (Concept Linking):** Generates dense vector embeddings for entities and builds bidirectional synonymy edges for entity pairs meeting cosine similarity thresholds ($\tau \ge 0.80$).
3. **Hippocampus (Associative Indexing & Recall):** Builds an in-memory sparse Knowledge Graph (KG) and executes **Personalized PageRank (PPR)** with power iteration to spread activation from query seed nodes across multi-hop graph intersections in a single traversal.
4. **sqlite-p2p Storage & Replication:** Graph schemas, passages, and bipartite entity mappings persist to SQLite with WAL mode, replicating across distributed agent swarms via Hyperswarm DHT when `swarm_topic` is specified.

---

## Features

- **Dual Access Layer:**
  - **ADK Memory Provider (`memory: provider: hipporag`)**: Ingests session turns automatically into hippocampal memory and retrieves relevant context via associative multi-hop spreading.
  - **ADK Tool Adapter (`tools: type: hipporag`)**: Explicit agent tool (`hipporag_retriever`) allowing agents to query or index documents on demand with full path explanations.
- **Pure Go & Zero CGO**: Runs cleanly with `CGO_ENABLED=0` across Linux, macOS, and Windows.
- **Explainability**: Outputs the shortest connecting entity paths that link query seeds to retrieved passages.

---

## Quickstart

### 1. Run with Console

Ensure `GOOGLE_API_KEY` is set in your environment:

```bash
export GOOGLE_API_KEY="your-gemini-api-key"

# Build agentic binary
go build -o agentic .

# Launch console with HippoRAG configuration
./agentic examples/hipporag/config.yaml console
```

### 2. Multi-Hop Walkthrough

Index three distinct passages in your agent conversation or tool call:

1. **Passage 1**: `"Aristotle was an ancient Greek philosopher who studied under Plato."`
2. **Passage 2**: `"Plato founded the Academy, an institution devoted to philosophical inquiry."`
3. **Passage 3**: `"The Academy was established in Athens to foster education and politics."`

Ask a multi-hop question that requires bridging entities across all three documents:

> **User:** *"Where was the school founded by the mentor of Aristotle located?"*

**HippoRAG Traversal:**
1. **Seed Extraction**: `["aristotle"]`
2. **Spreading Activation**:
   $$\text{Aristotle} \longrightarrow \text{Plato} \longrightarrow \text{Academy} \longrightarrow \text{Athens}$$
3. **Passage Ranking**: Passages containing `Athens`, `Academy`, and `Plato` receive top PageRank probability mass.
4. **Explanation Path**: `["aristotle", "plato", "academy", "athens"]`
5. **Answer**: *"The Academy, founded by Aristotle's mentor Plato, was located in Athens."*

---

## Configuration Reference

### Memory Provider

```yaml
memory:
  provider: hipporag
  db_path: ./data/hipporag.db     # Path to SQLite database (:memory: for ephemeral)
  enable_wal: true               # Enable Write-Ahead Logging
  swarm_topic: "my-swarm-topic"  # Optional 32-byte topic for P2P replication
  synonymy_threshold: 0.80       # Cosine similarity threshold for synonymy edges
  damping_factor: 0.85           # PageRank damping factor (alpha)
  top_k: 5                       # Default retrieved passages
```

### Tool Adapter

```yaml
tools:
  hipporag_retriever:
    type: hipporag
    description: "Associative memory and multi-hop knowledge retrieval tool"
    db_path: ./data/hipporag.db
    enable_wal: true
    swarm_topic: "my-swarm-topic"
    synonymy_threshold: 0.80
    damping_factor: 0.85
    top_k: 5
```
