# Web Search Examples

This directory contains two web search agent configurations:

- [gemini-search](gemini-search/): Uses Gemini's built-in `google_search` tool.
- [wasm-search](wasm-search/): Uses a sandboxed QuickJS-NG WebAssembly (`search.wasm`) tool with `env.http_fetch` domain allowlisting.
- [qjs-search](qjs-search/): Uses Agentic's built-in `pkg/sandbox` QuickJS engine (`modernc.org/quickjs`) with `allow_net`-gated `http_fetch` (no `.wasm` build needed).
