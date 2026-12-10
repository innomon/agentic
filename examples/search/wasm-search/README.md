# QuickJS-NG WASM Search Agent

An agent that performs web searches through a sandboxed QuickJS-NG WebAssembly tool (`search.wasm`), using Agentic's `env.http_fetch` host function with domain allowlisting.

## Architecture

- [search.js](search.js): JavaScript search implementation querying DuckDuckGo Instant Answer and Wikipedia OpenSearch APIs via `http_fetch`.
- [search_tool.c](search_tool.c): C bridge embedding `search.js` into QuickJS-NG (`libqjs.a`) and exposing Agentic's WASM tool ABI (`alloc`, `free`, `run_tool`).
- [config.yaml](config.yaml): Configures `web_search` (`type: wasm`) with `security.allowed_domains` restricted to `api.duckduckgo.com` and `en.wikipedia.org`.

## Building `search.wasm`

Requires `wasi-sdk` and [QuickJS-NG](https://github.com/quickjs-ng/quickjs) built for WASI (`libqjs.a`):

```bash
make -C examples/search/wasm-search
```

## Usage

```bash
./agentic examples/search/wasm-search/config.yaml console
```
