package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func TestDecodeRequest(t *testing.T) {
	raw := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1.0"}}`
	req, err := DecodeRequest([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.JSONRPC != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %s", req.JSONRPC)
	}
	if req.Method != "initialize" {
		t.Errorf("expected method initialize, got %s", req.Method)
	}
	if req.IsNotification() {
		t.Errorf("expected request with ID, got notification")
	}

	// Test notification
	notifRaw := `{"jsonrpc":"2.0","method":"initialized"}`
	notif, err := DecodeRequest([]byte(notifRaw))
	if err != nil {
		t.Fatalf("unexpected error decoding notification: %v", err)
	}
	if !notif.IsNotification() {
		t.Errorf("expected notification, got ID %v", notif.ID)
	}

	// Test invalid version
	invalidRaw := `{"jsonrpc":"1.0","id":2,"method":"foo"}`
	if _, err := DecodeRequest([]byte(invalidRaw)); err == nil {
		t.Errorf("expected error for invalid jsonrpc version")
	}
}

func TestResponseEncoding(t *testing.T) {
	res := NewResponse(42, map[string]string{"status": "ok"})
	b, err := EncodeFrame(res)
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}

	decoded, err := DecodeResponse(b)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if decoded.Error != nil {
		t.Errorf("unexpected error in response: %v", decoded.Error)
	}

	// Test error response
	errRes := NewErrorResponse(42, CodeSessionNotFound, "session not found", nil)
	b, err = EncodeFrame(errRes)
	if err != nil {
		t.Fatalf("encode error: %v", err)
	}
	decoded, err = DecodeResponse(b)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if decoded.Error == nil || decoded.Error.Code != CodeSessionNotFound {
		t.Errorf("expected error code %d, got %v", CodeSessionNotFound, decoded.Error)
	}
}

func TestStdioReaderWriter(t *testing.T) {
	var buf bytes.Buffer
	writer := NewStdioWriter(&buf)

	req1, _ := NewNotification("session.update", map[string]string{"status": "busy"})
	req2 := &Request{
		JSONRPC: JSONRPCVersion,
		ID:      "test-id-1",
		Method:  "session.send",
		Params:  json.RawMessage(`{"text":"hello"}`),
	}

	if err := writer.WriteFrame(req1); err != nil {
		t.Fatalf("write frame 1: %v", err)
	}
	if err := writer.WriteFrame(req2); err != nil {
		t.Fatalf("write frame 2: %v", err)
	}

	reader := NewStdioReader(&buf)

	read1, err := reader.ReadRequest()
	if err != nil {
		t.Fatalf("read 1 failed: %v", err)
	}
	if read1.Method != "session.update" || !read1.IsNotification() {
		t.Errorf("unexpected read 1: %+v", read1)
	}

	read2, err := reader.ReadRequest()
	if err != nil {
		t.Fatalf("read 2 failed: %v", err)
	}
	if read2.Method != "session.send" || read2.ID != "test-id-1" {
		t.Errorf("unexpected read 2: %+v", read2)
	}

	_, err = reader.ReadRequest()
	if err != io.EOF {
		t.Errorf("expected EOF, got %v", err)
	}
}
