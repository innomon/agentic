# QuickJS Sandbox Search Agent

An agent that performs web searches by executing JavaScript in Agentic's built-in `pkg/sandbox` QuickJS engine (`modernc.org/quickjs`), using `http_fetch` gated by `allow_net` — with no `.c`, `.h`, or `.wasm` build step required.

## How It Works

- [config.yaml](config.yaml) defines `js_search` (`type: sandbox`, `engine: quickjs`) with `allow_net` restricted to `api.duckduckgo.com` and `en.wikipedia.org`.
- The QuickJS VM exposes `http_fetch(urlOrOpts)` (returning `{status, headers, body, error}`) and `log(...)`.
- The agent writes and runs JavaScript snippets in `js_search` to query the allowed search APIs and parse results.

## Usage

```bash
./agentic examples/search/qjs-search/config.yaml console
```
