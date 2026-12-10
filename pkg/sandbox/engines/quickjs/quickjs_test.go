package quickjs

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/innomon/agentic/pkg/sandbox"
)

type mockTools struct {
	sandbox.ToolRegistry
	called bool
}

func (m *mockTools) CallTool(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	m.called = true
	return map[string]any{"result": "mocked"}, nil
}

func TestQuickJSBasic(t *testing.T) {
	vm := NewQuickJSVM()
	var logs strings.Builder
	host := &sandbox.HostContext{
		Logger: &logs,
	}
	cfg := sandbox.VMConfig{
		Type:    "quickjs",
		Timeout: time.Second,
	}

	if err := vm.Init(cfg, host); err != nil {
		t.Fatal(err)
	}
	defer vm.Close()

	res, err := vm.Run(context.Background(), "1 + 1")
	if err != nil {
		t.Fatal(err)
	}

	// QuickJS might return float64 or int
	if fmt.Sprint(res) != "2" {
		t.Errorf("expected 2, got %v (%T)", res, res)
	}

	_, err = vm.Run(context.Background(), "log('hello from js')")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(logs.String(), "hello from js") {
		t.Errorf("logs missing expected output: %q", logs.String())
	}
}

func TestQuickJSTools(t *testing.T) {
	vm := NewQuickJSVM()
	mt := &mockTools{}
	host := &sandbox.HostContext{
		Tools: mt,
	}
	cfg := sandbox.VMConfig{
		Type:       "quickjs",
		AllowTools: []string{"test_tool"},
	}

	if err := vm.Init(cfg, host); err != nil {
		t.Fatal(err)
	}
	defer vm.Close()

	res, err := vm.Run(context.Background(), "test_tool({foo: 'bar'})")
	if err != nil {
		t.Fatal(err)
	}

	if !mt.called {
		t.Error("mock tool was not called")
	}

	// Result from mock tool was map[string]any{"result": "mocked"}
	m, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T", res)
	}
	if m["result"] != "mocked" {
		t.Errorf("expected 'mocked', got %v", m["result"])
	}
}

func TestQuickJSHTTPFetchPolicy(t *testing.T) {
	t.Run("empty allow_net denies access", func(t *testing.T) {
		vm := NewQuickJSVM()
		if err := vm.Init(sandbox.VMConfig{Type: "quickjs"}, nil); err != nil {
			t.Fatal(err)
		}
		defer vm.Close()

		res, err := vm.Run(context.Background(), `http_fetch("https://api.duckduckgo.com/?q=go&format=json")`)
		if err != nil {
			t.Fatal(err)
		}
		m, ok := res.(map[string]any)
		if !ok {
			t.Fatalf("expected map result, got %T", res)
		}
		errMsg, _ := m["error"].(string)
		if !strings.Contains(errMsg, "allow_net is empty") {
			t.Fatalf("expected allow_net empty error, got %q", errMsg)
		}
	})

	t.Run("disallowed domain denied", func(t *testing.T) {
		vm := NewQuickJSVM()
		cfg := sandbox.VMConfig{
			Type:     "quickjs",
			AllowNet: []string{"api.duckduckgo.com"},
		}
		if err := vm.Init(cfg, nil); err != nil {
			t.Fatal(err)
		}
		defer vm.Close()

		res, err := vm.Run(context.Background(), `http_fetch({url: "https://example.com", method: "GET"})`)
		if err != nil {
			t.Fatal(err)
		}
		m, ok := res.(map[string]any)
		if !ok {
			t.Fatalf("expected map result, got %T", res)
		}
		errMsg, _ := m["error"].(string)
		if !strings.Contains(errMsg, "not in allow_net") {
			t.Fatalf("expected not in allow_net error, got %q", errMsg)
		}
	})

	t.Run("loopback blocked even with wildcard", func(t *testing.T) {
		vm := NewQuickJSVM()
		cfg := sandbox.VMConfig{
			Type:     "quickjs",
			AllowNet: []string{"*"},
		}
		if err := vm.Init(cfg, nil); err != nil {
			t.Fatal(err)
		}
		defer vm.Close()

		for _, u := range []string{"http://127.0.0.1:8080", "http://localhost:8080"} {
			res, err := vm.Run(context.Background(), fmt.Sprintf(`http_fetch(%q)`, u))
			if err != nil {
				t.Fatal(err)
			}
			m, ok := res.(map[string]any)
			if !ok {
				t.Fatalf("expected map result, got %T", res)
			}
			errMsg, _ := m["error"].(string)
			if !strings.Contains(errMsg, "private/loopback") {
				t.Fatalf("expected private/loopback error for %s, got %q", u, errMsg)
			}
		}
	})
}

func TestCheckAllowedNet(t *testing.T) {
	tests := []struct {
		url      string
		allowNet []string
		wantErr  bool
	}{
		{"https://api.duckduckgo.com/?q=test", []string{"api.duckduckgo.com"}, false},
		{"https://sub.wikipedia.org/wiki/Go", []string{"*.wikipedia.org"}, false},
		{"https://wikipedia.org/wiki/Go", []string{"*.wikipedia.org"}, false},
		{"https://evil.com", []string{"*.wikipedia.org"}, true},
		{"ftp://api.duckduckgo.com/file", []string{"api.duckduckgo.com"}, true},
		{"http://10.0.0.1/internal", []string{"*"}, true},
		{"http://192.168.1.1/internal", []string{"*"}, true},
	}

	for _, tc := range tests {
		err := checkAllowedNet(tc.url, tc.allowNet)
		if (err != nil) != tc.wantErr {
			t.Errorf("checkAllowedNet(%q, %v) err=%v, wantErr=%v", tc.url, tc.allowNet, err, tc.wantErr)
		}
	}
}
