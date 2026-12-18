package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Tencent/WeKnora/internal/agent/operations"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

const (
	connectionHeader = "Acp-Connection-Id"
	sessionHeader    = "Acp-Session-Id"
	idleTimeout      = 30 * time.Minute
)

type rpcRequest struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type object = map[string]any

func reply(req rpcRequest, result any, failure *rpcError) object {
	id := req.ID
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	message := object{"jsonrpc": "2.0", "id": id}
	if failure != nil {
		message["error"] = failure
	} else {
		message["result"] = result
	}
	return message
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func validID(id string) bool { return idPattern.MatchString(id) }

type identity struct {
	user, language string
	tenant         uint64
}

type scope struct {
	events    chan object
	streaming atomic.Bool
	mu        sync.Mutex
	run       *turn
}

func newScope() *scope { return &scope{events: make(chan object, 128)} }

type connection struct {
	user     string
	tenant   uint64
	ctx      context.Context
	close    context.CancelFunc
	root     *scope
	mu       sync.Mutex
	sessions map[string]*scope
	last     time.Time // guarded by Gateway.mu
}

type Gateway struct {
	native      bridge
	mu          sync.Mutex
	connections map[string]*connection
}

func New(router http.Handler) *Gateway {
	dispatcher := operations.NewHandlerDispatcher()
	dispatcher.Bind(router)
	return &Gateway{
		native:      bridge{router: router, dispatch: dispatcher},
		connections: make(map[string]*connection),
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		// Same-origin requests can arrive with a rewritten Host behind Vite
		// and production proxies. Browsers control Sec-Fetch-Site themselves.
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			(!strings.EqualFold(parsed.Host, r.Host) && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
			http.Error(w, "Origin is not allowed", http.StatusForbidden)
			return
		}
	}
	ctx := r.Context()
	caller := types.CallerFromContext(ctx)
	if caller.UserID == "" || caller.TenantID == 0 || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
		http.Error(w, "A signed-in workspace user is required", http.StatusForbidden)
		return
	}
	id := identity{user: caller.UserID, tenant: caller.TenantID, language: r.Header.Get("Accept-Language")}

	var req rpcRequest
	if r.Method == http.MethodPost {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
			writeJSON(w, 400, reply(rpcRequest{}, nil, &rpcError{Code: -32700, Message: "Invalid JSON"}))
			return
		}
		if req.Version != "2.0" || req.Method == "" || !validRequestID(req.ID) {
			writeJSON(w, 400, reply(rpcRequest{}, nil, &rpcError{Code: -32600, Message: "Invalid JSON-RPC request"}))
			return
		}
		if req.Method == "initialize" {
			g.initialize(w, req, id)
			return
		}
	}

	key := r.Header.Get(connectionHeader)
	g.mu.Lock()
	conn := g.connections[key]
	if conn == nil || conn.user != id.user || conn.tenant != id.tenant {
		g.mu.Unlock()
		http.Error(w, "Unknown ACP connection", http.StatusNotFound)
		return
	}
	conn.last = time.Now()
	if r.Method == http.MethodDelete {
		delete(g.connections, key)
		conn.close()
	}
	g.mu.Unlock()

	switch r.Method {
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case http.MethodGet:
		stream := conn.root
		if session := r.Header.Get(sessionHeader); session != "" {
			var failure *rpcError
			stream, failure = g.sessionScope(r.Context(), conn, id, session)
			if failure != nil {
				writeJSON(w, http.StatusNotFound, failure)
				return
			}
		}
		g.stream(w, r, conn, stream)
	case http.MethodPost:
		g.post(w, r, conn, id, req)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func validRequestID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	var value any
	if json.Unmarshal(id, &value) != nil {
		return false
	}
	switch value.(type) {
	case string, float64:
		return true
	default:
		return false
	}
}

func (g *Gateway) initialize(w http.ResponseWriter, req rpcRequest, id identity) {
	var params struct {
		Version int `json:"protocolVersion"`
	}
	if len(req.ID) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Version < 1 {
		writeJSON(w, 400, reply(req, nil, invalidParams("ACP protocol version is required")))
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for key, conn := range g.connections {
		conn.mu.Lock()
		busy := conn.root.streaming.Load()
		for _, stream := range conn.sessions {
			busy = busy || stream.streaming.Load()
		}
		conn.mu.Unlock()
		if !busy && now.Sub(conn.last) > idleTimeout {
			delete(g.connections, key)
			conn.close()
		}
	}
	if len(g.connections) >= 1024 {
		writeJSON(w, 503, reply(req, nil, &rpcError{Code: -32000, Message: "ACP connection capacity reached"}))
		return
	}
	key := uuid.NewString()
	ctx, cancel := context.WithCancel(context.Background())
	g.connections[key] = &connection{
		user: id.user, tenant: id.tenant, ctx: ctx, close: cancel,
		root: newScope(), sessions: make(map[string]*scope), last: now,
	}
	w.Header().Set(connectionHeader, key)
	writeJSON(w, 200, reply(req, object{"protocolVersion": 1, "agentCapabilities": object{"loadSession": false}}, nil))
}

func (g *Gateway) sessionScope(ctx context.Context, conn *connection, id identity, session string) (*scope, *rpcError) {
	if !validID(session) {
		return nil, invalidParams("Invalid session ID")
	}
	conn.mu.Lock()
	existing := conn.sessions[session]
	conn.mu.Unlock()
	if existing != nil {
		return existing, nil
	}
	res, err := g.native.call(ctx, id, "GET", "/api/v1/sessions/"+session, nil)
	var envelope struct {
		Data struct {
			ID       string `json:"id"`
			UserID   string `json:"user_id"`
			TenantID uint64 `json:"tenant_id"`
			Kind     string `json:"kind"`
		} `json:"data"`
	}
	if err != nil || res.Status != 200 || json.Unmarshal(res.Body, &envelope) != nil ||
		envelope.Data.ID != session || envelope.Data.UserID != id.user || envelope.Data.TenantID != id.tenant || envelope.Data.Kind != "" {
		return nil, &rpcError{Code: -32000, Message: "Session not found"}
	}
	return conn.addSession(session)
}

func (c *connection) addSession(id string) (*scope, *rpcError) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing := c.sessions[id]; existing != nil {
		return existing, nil
	}
	if len(c.sessions) >= 128 {
		return nil, &rpcError{Code: -32000, Message: "ACP connection session capacity reached"}
	}
	s := newScope()
	c.sessions[id] = s
	return s, nil
}

func (g *Gateway) stream(w http.ResponseWriter, r *http.Request, c *connection, stream *scope) {
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") && !strings.Contains(r.Header.Get("Accept"), "*/*") {
		w.WriteHeader(http.StatusNotAcceptable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if !stream.streaming.CompareAndSwap(false, true) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer stream.streaming.Store(false)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	flusher.Flush()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
		case event := <-stream.events:
			encoded, err := json.Marshal(event)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", encoded); err != nil {
				return
			}
		}
		flusher.Flush()
	}
}

func send(ctx context.Context, target *scope, message object) bool {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case target.events <- message:
		return true
	case <-ctx.Done():
	case <-timer.C:
	}
	return false
}

func invalidParams(message string) *rpcError { return &rpcError{Code: -32602, Message: message} }
