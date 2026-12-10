package quickjs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/innomon/agentic/pkg/sandbox"
	"modernc.org/quickjs"
)

type QuickJSVM struct {
	mu sync.Mutex
	vm *quickjs.VM
}

func NewQuickJSVM() sandbox.SandboxVM {
	return &QuickJSVM{}
}

func (v *QuickJSVM) Init(cfg sandbox.VMConfig, host *sandbox.HostContext) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	vm, err := quickjs.NewVM()
	if err != nil {
		return err
	}
	v.vm = vm

	if cfg.MemoryLimitMB > 0 {
		v.vm.SetMemoryLimit(uintptr(cfg.MemoryLimitMB * 1024 * 1024))
	}
	if cfg.Timeout > 0 {
		v.vm.SetEvalTimeout(cfg.Timeout)
	}

	// Register log
	err = v.vm.RegisterFunc("log", func(args ...any) any {
		if host != nil && host.Logger != nil {
			for i, arg := range args {
				if i > 0 {
					io.WriteString(host.Logger, " ")
				}
				fmt.Fprint(host.Logger, arg)
			}
			io.WriteString(host.Logger, "\n")
		}
		return nil
	}, false)
	if err != nil {
		return err
	}

	// Inject Env (Secrets)
	for k, val := range cfg.Env {
		v.vm.RegisterFunc(k, func(args ...any) any {
			return val
		}, false)
	}

	// Register getSecret (helper)
	err = v.vm.RegisterFunc("getSecret", func(args ...any) any {
		if len(args) > 0 {
			if key, ok := args[0].(string); ok {
				if val, ok := cfg.Env[key]; ok {
					return val
				}
			}
		}
		return nil
	}, false)
	if err != nil {
		return err
	}

	// Register http_fetch (gated by cfg.AllowNet)
	if err := v.registerHTTPFetch(cfg); err != nil {
		return err
	}

	// Inject tools
	for _, toolName := range cfg.AllowTools {
		name := toolName
		err = v.vm.RegisterFunc(name, func(args ...any) any {
			var toolArgs map[string]any
			if len(args) > 0 {
				if m, ok := args[0].(map[string]any); ok {
					toolArgs = m
				}
			}
			if toolArgs == nil {
				toolArgs = make(map[string]any)
			}

			res, err := host.Tools.CallTool(context.Background(), name, toolArgs)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}

			val, err := v.toValue(res)
			if err != nil {
				return map[string]any{"error": fmt.Sprintf("failed to convert result: %v", err)}
			}
			return val
		}, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func (v *QuickJSVM) toValue(val any) (any, error) {
	if val == nil {
		return nil, nil
	}

	switch t := val.(type) {
	case map[string]any:
		obj, err := v.vm.NewObjectValue()
		if err != nil {
			return nil, err
		}
		for k, v2 := range t {
			atom, err := v.vm.NewAtom(k)
			if err != nil {
				return nil, err
			}
			converted, err := v.toValue(v2)
			if err != nil {
				return nil, err
			}
			if err := v.vm.SetProperty(obj, atom, converted); err != nil {
				return nil, err
			}
		}
		return obj, nil
	case []any:
		obj, err := v.vm.NewObjectValue()
		if err != nil {
			return nil, err
		}
		for i, v2 := range t {
			atom, err := v.vm.NewAtom(fmt.Sprint(i))
			if err != nil {
				return nil, err
			}
			converted, err := v.toValue(v2)
			if err != nil {
				return nil, err
			}
			if err := v.vm.SetProperty(obj, atom, converted); err != nil {
				return nil, err
			}
		}
		lengthAtom, _ := v.vm.NewAtom("length")
		v.vm.SetProperty(obj, lengthAtom, len(t))
		return obj, nil
	default:
		return val, nil
	}
}

func (v *QuickJSVM) Run(ctx context.Context, code string) (any, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.vm == nil {
		return nil, fmt.Errorf("QuickJS VM not initialized")
	}

	val, err := v.vm.EvalValue(code, 0)
	if err != nil {
		return nil, err
	}
	defer val.Free()

	// Convert back to Go type
	return v.fromValue(val)
}

func (v *QuickJSVM) fromValue(val quickjs.Value) (any, error) {
	if val.IsUndefined() {
		return nil, nil
	}

	// Try MarshalJSON for complex objects
	data, err := val.MarshalJSON()
	if err == nil && len(data) > 0 && string(data) != "undefined" {
		var res any
		if err := json.Unmarshal(data, &res); err == nil {
			return res, nil
		}
	}

	return val.Any()
}

func (v *QuickJSVM) Reset() error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.vm != nil {
		v.vm.Close()
	}
	return nil
}

func (v *QuickJSVM) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.vm != nil {
		err := v.vm.Close()
		v.vm = nil
		return err
	}
	return nil
}

func init() {
	sandbox.RegisterVMEngine("quickjs", NewQuickJSVM)
}

const maxHTTPResponseBody = 4 * 1024 * 1024 // 4MB

func (v *QuickJSVM) registerHTTPFetch(cfg sandbox.VMConfig) error {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	return v.vm.RegisterFunc("http_fetch", func(args ...any) any {
		normArgs := make([]any, len(args))
		for i, arg := range args {
			switch a := arg.(type) {
			case *quickjs.Object:
				var m map[string]any
				if err := a.Into(&m); err == nil && m != nil {
					normArgs[i] = m
					continue
				}
			case quickjs.Value:
				if converted, err := v.fromValue(a); err == nil {
					normArgs[i] = converted
					continue
				}
			}
			normArgs[i] = arg
		}
		resMap := executeHTTPFetch(normArgs, cfg.AllowNet, timeout)
		val, err := v.toValue(resMap)
		if err != nil {
			return map[string]any{"error": fmt.Sprintf("failed to convert response: %v", err)}
		}
		return val
	}, false)
}

func executeHTTPFetch(args []any, allowNet []string, timeout time.Duration) map[string]any {
	if len(args) == 0 {
		return map[string]any{"error": "http_fetch requires a URL string or request object"}
	}

	var rawURL, method, body string
	headers := make(map[string]string)

	switch first := args[0].(type) {
	case string:
		rawURL = first
		if len(args) > 1 {
			if opts, ok := args[1].(map[string]any); ok {
				method, body = parseRequestOptions(opts, headers)
			}
		}
	case map[string]any:
		if u, ok := first["url"].(string); ok {
			rawURL = u
		}
		method, body = parseRequestOptions(first, headers)
	default:
		return map[string]any{"error": fmt.Sprintf("http_fetch first argument must be a URL string or request object, got %T", first)}
	}

	if err := checkAllowedNet(rawURL, allowNet); err != nil {
		return map[string]any{"error": err.Error()}
	}

	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	if body != "" {
		bodyReader = io.LimitReader(strings.NewReader(body), maxHTTPResponseBody)
	}

	req, err := http.NewRequest(method, rawURL, bodyReader)
	if err != nil {
		return map[string]any{"error": fmt.Sprintf("failed to create request: %v", err)}
	}
	for k, val := range headers {
		req.Header.Set(k, val)
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return map[string]any{"error": fmt.Sprintf("HTTP request failed: %v", err)}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPResponseBody))
	if err != nil {
		return map[string]any{"error": fmt.Sprintf("failed to read response body: %v", err)}
	}

	respHeaders := make(map[string]any, len(resp.Header))
	for k := range resp.Header {
		respHeaders[k] = resp.Header.Get(k)
	}

	return map[string]any{
		"status":  resp.StatusCode,
		"headers": respHeaders,
		"body":    string(respBody),
	}
}

func parseRequestOptions(opts map[string]any, headers map[string]string) (method, body string) {
	if m, ok := opts["method"].(string); ok {
		method = m
	}
	if b, ok := opts["body"].(string); ok {
		body = b
	}
	if h, ok := opts["headers"].(map[string]any); ok {
		for k, val := range h {
			if s, ok := val.(string); ok {
				headers[k] = s
			}
		}
	}
	return method, body
}

func checkAllowedNet(rawURL string, allowNet []string) error {
	if len(allowNet) == 0 {
		return fmt.Errorf("network access denied: allow_net is empty")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("unsupported scheme %q: only http/https allowed", parsed.Scheme)
	}

	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("empty host in URL")
	}

	if strings.EqualFold(host, "localhost") {
		return fmt.Errorf("access to private/loopback addresses denied: %s", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return fmt.Errorf("access to private/loopback addresses denied: %s", host)
		}
	}

	for _, allowed := range allowNet {
		if allowed == "*" || host == allowed {
			return nil
		}
		if strings.HasPrefix(allowed, "*.") {
			suffix := allowed[1:] // ".example.com"
			if strings.HasSuffix(host, suffix) || host == allowed[2:] {
				return nil
			}
		}
	}

	return fmt.Errorf("domain %q not in allow_net", host)
}
