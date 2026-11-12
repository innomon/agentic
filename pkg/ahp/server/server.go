package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/innomon/agentic/pkg/ahp/bridge"
	"github.com/innomon/agentic/pkg/ahp/protocol"
	"github.com/innomon/agentic/pkg/auth"
)

// Config configures the AHP server.
type Config struct {
	Path     string
	Verifier *auth.JWTVerifier
}

// Server implements the HTTP and WebSocket endpoints for the VS Code Agent Host Protocol.
type Server struct {
	cfg      Config
	bridge   *bridge.AgentBridge
	upgrader websocket.Upgrader

	mu    sync.Mutex
	conns map[*ClientConn]struct{}
}

// New creates a new AHP Server.
func New(b *bridge.AgentBridge, cfg Config) *Server {
	if cfg.Path == "" {
		cfg.Path = "/ahp"
	}

	return &Server{
		cfg:    cfg,
		bridge: b,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  8192,
			WriteBufferSize: 8192,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
		conns: make(map[*ClientConn]struct{}),
	}
}

func (s *Server) removeConn(c *ClientConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, c)
}

func (s *Server) addConn(c *ClientConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns[c] = struct{}{}
}

func isLocalhost(r *http.Request) bool {
	if r == nil {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// authenticate validates the connection request.
func (s *Server) authenticate(r *http.Request) (string, error) {
	if s.cfg.Verifier == nil {
		return "anonymous", nil
	}

	if os.Getenv("BYPASS_AUTH") == "true" && isLocalhost(r) {
		return "local-dev", nil
	}

	authHeader := r.Header.Get("Authorization")
	var tokenStr string
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
	} else if tokenParam := r.URL.Query().Get("token"); tokenParam != "" {
		tokenStr = tokenParam
	}

	if tokenStr == "" {
		return "", fmt.Errorf("missing or invalid Authorization token")
	}

	claims, err := s.cfg.Verifier.Verify(tokenStr)
	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}

	return claims.UserID, nil
}

// ServeHTTP handles both WebSocket upgrade requests and HTTP JSON-RPC calls.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, err := s.authenticate(r)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error": %q}`, err.Error()), http.StatusUnauthorized)
		return
	}

	if websocket.IsWebSocketUpgrade(r) {
		ws, err := s.upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("ahp: upgrade error: %v", err)
			return
		}

		clientID := uuid.New().String()
		conn := NewClientConn(s, ws, clientID, userID)
		s.addConn(conn)
		go conn.Start()
		return
	}

	// HTTP POST JSON-RPC handler for stateless requests
	if r.Method == http.MethodPost {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}

		req, err := protocol.DecodeRequest(body)
		if err != nil {
			errRes := protocol.NewErrorResponse(nil, protocol.CodeParseError, err.Error(), nil)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(errRes)
			return
		}

		// Handle initialize or session.list statelessly over HTTP
		var res *protocol.Response
		switch req.Method {
		case "initialize":
			var serverTools []string
			if s.bridge.ServerTools() != nil {
				for _, def := range s.bridge.ServerTools().ListDefinitions() {
					serverTools = append(serverTools, def.Name)
				}
			}
			res = protocol.NewResponse(req.ID, protocol.InitializeResult{
				ProtocolVersion: "1.0",
				HostInfo: protocol.HostInfo{
					Name:    "Agentic Agent Host",
					Version: "1.0.0",
				},
				Capabilities: protocol.HostCapabilities{
					MultiClient:         true,
					SessionPersistence:  true,
					Streaming:           true,
					ClientTools:         true,
					ServerTools:         serverTools,
					SupportedTransports: []string{"websocket", "stdio", "http"},
				},
			})
		case "session.list":
			summaries := s.bridge.SessionManager().ListSessions()
			res = protocol.NewResponse(req.ID, protocol.SessionListResult{
				Sessions: summaries,
			})
		default:
			res = protocol.NewErrorResponse(req.ID, protocol.CodeMethodNotFound, "method not supported over stateless HTTP: "+req.Method, nil)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok","service":"Agentic VS Code Agent Host Protocol"}`))
}

// Close gracefully closes all active connections.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for conn := range s.conns {
		conn.Close()
	}
	return nil
}
