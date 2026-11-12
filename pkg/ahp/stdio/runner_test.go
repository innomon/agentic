package stdio

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"iter"
	"testing"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/ahp/session"
	"github.com/innomon/agentic/pkg/ahp/tools"
)

func createTestBridge(t *testing.T) *bridge.AgentBridge {
	t.Helper()
	a, err := agent.New(agent.Config{
		Name:        "test-agent",
		Description: "test agent",
		Run: func(ctx agent.InvocationContext) iter.Seq2[*adksession.Event, error] {
			return func(yield func(*adksession.Event, error) bool) {
				ev := adksession.NewEvent(ctx, "inv-1")
				ev.Author = "test-agent"
				ev.Content = &genai.Content{
					Parts: []*genai.Part{
						{Text: "Stdio Response"},
					},
				}
				yield(ev, nil)
			}
		},
	})
	if err != nil {
		t.Fatalf("failed to create agent: %v", err)
	}

	b, err := bridge.New(bridge.Config{
		LauncherConfig: &launcher.Config{
			AgentLoader:    agent.NewSingleLoader(a),
			SessionService: adksession.InMemoryService(),
		},
		SessionManager: session.NewManager(),
		ServerTools:    tools.NewServerRegistry(),
	})
	if err != nil {
		t.Fatalf("failed to create bridge: %v", err)
	}
	return b
}

func TestStdioRunner(t *testing.T) {
	b := createTestBridge(t)

	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()

	runner := NewRunner(b, inReader, outWriter)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		_ = runner.Run(ctx)
	}()

	// Send initialize
	stdioWriter := protocol.NewStdioWriter(inWriter)
	stdioReader := protocol.NewStdioReader(outReader)

	initReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      1,
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":"1.0"}`),
	}
	if err := stdioWriter.WriteFrame(initReq); err != nil {
		t.Fatalf("failed to write init: %v", err)
	}

	res1, err := stdioReader.ReadResponse()
	if err != nil {
		t.Fatalf("read init response error: %v", err)
	}
	if res1.Error != nil {
		t.Errorf("init error: %v", res1.Error)
	}

	// Send session.create
	createReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      2,
		Method:  "session.create",
		Params:  json.RawMessage(`{"title":"Stdio Test"}`),
	}
	if err := stdioWriter.WriteFrame(createReq); err != nil {
		t.Fatalf("write create error: %v", err)
	}

	res2, err := stdioReader.ReadResponse()
	if err != nil {
		t.Fatalf("read create response error: %v", err)
	}
	if res2.Error != nil {
		t.Errorf("create error: %v", res2.Error)
	}

	// Send message
	sendReq := &protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      3,
		Method:  "session.send",
		Params:  json.RawMessage(`{"text":"Hello Stdio"}`),
	}
	if err := stdioWriter.WriteFrame(sendReq); err != nil {
		t.Fatalf("write send error: %v", err)
	}

	res3, err := stdioReader.ReadResponse()
	if err != nil {
		t.Fatalf("read send response error: %v", err)
	}
	if res3.Error != nil {
		t.Errorf("send error: %v", res3.Error)
	}

	// Read next frame - should be stream chunk or status
	timer := time.After(1 * time.Second)
	readChan := make(chan *protocol.Request, 1)

	go func() {
		frame, _ := stdioReader.ReadRequest()
		if frame != nil {
			readChan <- frame
		}
	}()

	select {
	case frame := <-readChan:
		if frame.Method == "" && frame.ID == nil {
			t.Errorf("empty frame received: %+v", frame)
		}
	case <-timer:
		t.Errorf("timed out waiting for stream frame")
	}

	cancel()
	_ = inWriter.Close()
	_ = outWriter.Close()
}

func TestStdioRunnerDirectBuffer(t *testing.T) {
	b := createTestBridge(t)
	var inBuf bytes.Buffer
	var outBuf bytes.Buffer

	writer := protocol.NewStdioWriter(&inBuf)
	_ = writer.WriteFrame(&protocol.Request{
		JSONRPC: protocol.JSONRPCVersion,
		ID:      "init-1",
		Method:  "initialize",
	})

	runner := NewRunner(b, &inBuf, &outBuf)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_ = runner.Run(ctx)

	reader := protocol.NewStdioReader(&outBuf)
	resp, err := reader.ReadResponse()
	if err != nil && err != io.EOF {
		t.Fatalf("error reading output: %v", err)
	}
	_ = resp
}
