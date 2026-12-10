# Web Search Examples

This directory contains three web search agent configurations, each illustrating a different tool execution model:

- [gemini-search](gemini-search/): Uses Gemini's built-in `google_search` tool.
- [wasm-search](wasm-search/): Uses a sandboxed QuickJS-NG WebAssembly (`search.wasm`) tool with `env.http_fetch` domain allowlisting.
- [qjs-search](qjs-search/): Uses Agentic's built-in `pkg/sandbox` QuickJS engine (`modernc.org/quickjs`) with `allow_net`-gated `http_fetch` (no `.wasm` build needed).

## Comparison

| Approach | Tool Type | Model Support | Network Policy | Build Step | Execution Model |
| :--- | :--- | :--- | :--- | :--- | :--- |
| [gemini-search](gemini-search/) | `gemini` | Gemini only | Managed by Google | None | Server-side Google Search |
| [wasm-search](wasm-search/) | `wasm` | Any LLM | `security.allowed_domains` | `wasi-sdk` + `libqjs.a` | Fixed-capability WASM (`{query}`) |
| [qjs-search](qjs-search/) | `sandbox` (`quickjs`) | Any LLM | `allow_net` | None | Dynamic JS code execution |

## Pros & Cons

### 1. `gemini-search` (Gemini Built-in `google_search`)

- **Pros:**
  - Zero setup, no external APIs or build steps.
  - Full Google Search index quality, ranking, and freshness.
- **Cons:**
  - Locked to Gemini models (not usable with OpenAI, Ollama, or local `ml` models).
  - Search behavior, endpoints, and filtering are opaque and cannot be customized.

### 2. `wasm-search` (QuickJS-NG WASI `search.wasm`)

- **Pros:**
  - Works with any LLM provider.
  - Fixed-capability surface: the LLM can only pass `{"query": "..."}` and cannot execute arbitrary code.
  - Strong memory/filesystem/network isolation via `wazero` and `security.allowed_domains`.
  - Self-contained `.wasm` artifact suitable for OCI distribution (`oci_ref`).
- **Cons:**
  - Requires `wasi-sdk` and QuickJS-NG (`libqjs.a`) to rebuild `search.wasm` when changing search logic.
  - Larger module footprint (~1.3 MB) and higher memory limit (`512` pages / 32 MB) compared to a pure-compiled C/TinyGo WASM tool.

### 3. `qjs-search` (Built-in `pkg/sandbox` QuickJS + `allow_net`)

- **Pros:**
  - Works with any LLM provider and requires **no C/WASI compiler or `.wasm` build step**.
  - Pure Go (`modernc.org/quickjs`) with `allow_net` domain allowlisting and loopback/private IP blocking.
  - Flexible: the agent can adapt query construction, headers, or JSON parsing in JS on the fly.
- **Cons:**
  - The LLM writes and executes arbitrary JavaScript inside the sandbox rather than calling a fixed-schema search tool (slightly higher prompt/token overhead and less predictable than a fixed tool).
  - Relies on public/no-auth APIs (e.g. DuckDuckGo Instant Answer, Wikipedia) unless API keys are injected via `env`.

## When to Use Which

- **Use [gemini-search](gemini-search/)** when you are using Gemini models and want the highest-quality general web search with minimal configuration.
- **Use [wasm-search](wasm-search/)** when you need a locked-down, fixed-schema `web_search(query)` tool across non-Gemini models, strict `wazero` sandboxing, or OCI-packaged `.wasm` distribution.
- **Use [qjs-search](qjs-search/)** when you want model-agnostic web/API search using only YAML config (no `.wasm` toolchain), or when the agent benefits from writing custom JS to query and transform API responses.
