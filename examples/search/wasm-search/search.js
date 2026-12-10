// QuickJS-NG WASI search tool for Agentic.
//
// Host globals provided by search_tool.c:
//   http_fetch(reqJson: string) -> string (JSON {status, headers, body, error})
//   log_msg(msg: string) -> void

function fetchJSON(url) {
  const raw = http_fetch(JSON.stringify({
    url: url,
    method: "GET",
    headers: {
      "Accept": "application/json",
      "User-Agent": "agentic-wasm-search/1.0"
    }
  }));
  const resp = JSON.parse(raw);
  if (resp.error) {
    throw new Error(resp.error);
  }
  if (resp.status < 200 || resp.status >= 300) {
    throw new Error("HTTP " + resp.status + " from " + url);
  }
  return JSON.parse(resp.body);
}

function searchDuckDuckGo(query) {
  const url = "https://api.duckduckgo.com/?q=" + encodeURIComponent(query) +
    "&format=json&no_html=1&skip_disambig=1";
  const data = fetchJSON(url);
  const results = [];

  if (data.AbstractText) {
    results.push({
      title: data.Heading || query,
      snippet: data.AbstractText,
      url: data.AbstractURL || "",
      source: data.AbstractSource || "DuckDuckGo"
    });
  }

  if (Array.isArray(data.RelatedTopics)) {
    for (let i = 0; i < data.RelatedTopics.length && results.length < 5; i++) {
      const topic = data.RelatedTopics[i];
      if (topic && topic.Text && topic.FirstURL) {
        results.push({
          title: topic.Text.split(" - ")[0],
          snippet: topic.Text,
          url: topic.FirstURL,
          source: "DuckDuckGo"
        });
      } else if (topic && Array.isArray(topic.Topics)) {
        for (let j = 0; j < topic.Topics.length && results.length < 5; j++) {
          const sub = topic.Topics[j];
          if (sub && sub.Text && sub.FirstURL) {
            results.push({
              title: sub.Text.split(" - ")[0],
              snippet: sub.Text,
              url: sub.FirstURL,
              source: "DuckDuckGo"
            });
          }
        }
      }
    }
  }
  return results;
}

function searchWikipedia(query) {
  const url = "https://en.wikipedia.org/w/api.php?action=opensearch&search=" +
    encodeURIComponent(query) + "&limit=5&namespace=0&format=json";
  const data = fetchJSON(url);
  const results = [];
  if (Array.isArray(data) && data.length >= 4) {
    const titles = data[1] || [];
    const snippets = data[2] || [];
    const urls = data[3] || [];
    for (let i = 0; i < titles.length; i++) {
      results.push({
        title: titles[i],
        snippet: snippets[i] || "",
        url: urls[i] || "",
        source: "Wikipedia"
      });
    }
  }
  return results;
}

globalThis.search = function(inputJson) {
  let args = {};
  try {
    args = JSON.parse(inputJson || "{}");
  } catch (e) {
    return JSON.stringify({ error: "invalid input JSON: " + e.message });
  }

  const query = (args.query || args.q || "").trim();
  if (!query) {
    return JSON.stringify({ error: "missing required 'query' parameter" });
  }

  log_msg("Searching via QuickJS-NG WASI for: " + query);

  const errors = [];
  let results = [];

  try {
    results = searchDuckDuckGo(query);
  } catch (e) {
    errors.push("DuckDuckGo: " + e.message);
  }

  if (results.length === 0) {
    try {
      results = searchWikipedia(query);
    } catch (e) {
      errors.push("Wikipedia: " + e.message);
    }
  }

  return JSON.stringify({
    query: query,
    results: results,
    errors: errors.length > 0 ? errors : undefined
  });
};
