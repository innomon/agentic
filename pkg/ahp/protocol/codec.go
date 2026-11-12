package protocol

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// DecodeRequest parses a raw JSON byte slice into a Request.
func DecodeRequest(data []byte) (*Request, error) {
	var req Request
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, fmt.Errorf("invalid json-rpc request: %w", err)
	}
	if req.JSONRPC != JSONRPCVersion {
		return nil, fmt.Errorf("unsupported jsonrpc version: %q, expected %q", req.JSONRPC, JSONRPCVersion)
	}
	if req.Method == "" {
		return nil, fmt.Errorf("missing method in jsonrpc request")
	}
	return &req, nil
}

// DecodeResponse parses a raw JSON byte slice into a Response.
func DecodeResponse(data []byte) (*Response, error) {
	var resp Response
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("invalid json-rpc response: %w", err)
	}
	if resp.JSONRPC != JSONRPCVersion {
		return nil, fmt.Errorf("unsupported jsonrpc version: %q, expected %q", resp.JSONRPC, JSONRPCVersion)
	}
	return &resp, nil
}

// EncodeFrame serializes any JSON-RPC struct (Request or Response) to bytes.
func EncodeFrame(v any) ([]byte, error) {
	return json.Marshal(v)
}

// StdioReader reads line-delimited JSON-RPC messages from an io.Reader.
type StdioReader struct {
	scanner *bufio.Scanner
}

// NewStdioReader returns a new StdioReader.
func NewStdioReader(r io.Reader) *StdioReader {
	scanner := bufio.NewScanner(r)
	// Allow large messages up to 10MB
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)
	return &StdioReader{scanner: scanner}
}

// ReadRequest reads the next JSON-RPC request line.
func (sr *StdioReader) ReadRequest() (*Request, error) {
	for sr.scanner.Scan() {
		line := sr.scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		return DecodeRequest(line)
	}
	if err := sr.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

// ReadResponse reads the next JSON-RPC response line.
func (sr *StdioReader) ReadResponse() (*Response, error) {
	for sr.scanner.Scan() {
		line := sr.scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		return DecodeResponse(line)
	}
	if err := sr.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

// ReadRaw reads the next non-empty JSON line.
func (sr *StdioReader) ReadRaw() ([]byte, error) {
	for sr.scanner.Scan() {
		line := sr.scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		cp := make([]byte, len(line))
		copy(cp, line)
		return cp, nil
	}
	if err := sr.scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

// StdioWriter writes JSON-RPC frames followed by newline to an io.Writer.
type StdioWriter struct {
	writer io.Writer
}

// NewStdioWriter returns a new StdioWriter.
func NewStdioWriter(w io.Writer) *StdioWriter {
	return &StdioWriter{writer: w}
}

// WriteFrame writes a frame followed by a newline.
func (sw *StdioWriter) WriteFrame(v any) error {
	data, err := EncodeFrame(v)
	if err != nil {
		return fmt.Errorf("encode frame: %w", err)
	}
	data = append(data, '\n')
	_, err = sw.writer.Write(data)
	return err
}
