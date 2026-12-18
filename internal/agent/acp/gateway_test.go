package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/types"
)

func acpRequest(g *Gateway, method, body, key, session, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/session-qa/acp", strings.NewReader(body))
	ctx := types.WithCaller(req.Context(), types.Caller{UserID: user, TenantID: 7})
	req = req.WithContext(types.WithPrincipalAuthSource(ctx, types.AuthSourceWeb))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set(connectionHeader, key)
	req.Header.Set(sessionHeader, session)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, req)
	return w
}

func handshake(t *testing.T, g *Gateway) (string, *connection) {
	t.Helper()
	w := acpRequest(g, "POST", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`, "", "", "owner")
	key := w.Header().Get(connectionHeader)
	if w.Code != 200 || key == "" {
		t.Fatalf("initialize returned %d %s", w.Code, w.Body)
	}
	t.Cleanup(func() { acpRequest(g, "DELETE", "", key, "", "owner") })
	return key, g.connections[key]
}

func receive(t *testing.T, s *scope) string {
	t.Helper()
	select {
	case ev := <-s.events:
		payload, _ := json.Marshal(ev)
		return string(payload)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ACP output")
		return ""
	}
}

const testPrompt = `{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"session-1","prompt":[{"type":"text","text":"Read this"}],"_meta":{"weknora":{"agentId":"agent-1","attachmentIds":["doc-1"]}}}}`
const testCancel = `{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"session-1"}}`

func TestGatewayStreamsNativeFramesInOrder(t *testing.T) {
	var created, prompts atomic.Int32
	native := http.NewServeMux()
	native.HandleFunc("POST /api/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		created.Add(1)
		dispatch, _ := types.InternalDispatchFromContext(r.Context())
		if dispatch.UserID != "owner" || dispatch.TenantID != 7 {
			t.Error("session create did not inherit the verified identity")
		}
		writeJSON(w, 201, object{"data": object{"id": "session-1"}})
	})
	native.HandleFunc("POST /api/v1/agent-chat/session-1", func(w http.ResponseWriter, r *http.Request) {
		prompts.Add(1)
		dispatch, _ := types.InternalDispatchFromContext(r.Context())
		var body struct {
			Agent       string   `json:"agent_id"`
			Query       string   `json:"query"`
			Enabled     bool     `json:"agent_enabled"`
			Attachments []string `json:"attachment_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Agent != "agent-1" ||
			body.Query != "Read this" || !body.Enabled || len(body.Attachments) != 1 || body.Attachments[0] != "doc-1" ||
			!IsNativePrompt(r.Context()) || dispatch.UserID != "owner" || dispatch.TenantID != 7 || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected native prompt: %+v, %v", body, err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		frames := []string{
			`{"response_type":"answer","content":"First"}`,
			`{"response_type":"tool_call","data":{"tool_call_id":"tool-1","tool_name":"search"}}`,
			`{"response_type":"tool_result","data":{"tool_call_id":"tool-1","success":true}}`,
			`{"response_type":"answer","content":"Last"}`,
			`{"response_type":"complete"}`,
			`{"response_type":"complete"}`,
		}
		for _, frame := range frames {
			if _, err := fmt.Fprintf(w, "data: %s\n\n", frame); err != nil {
				return
			}
		}
	})
	g := New(native)
	key, conn := handshake(t, g)
	if w := acpRequest(g, "POST", `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/","mcpServers":[]}}`, key, "", "owner"); w.Code != 202 {
		t.Fatalf("new session returned %d", w.Code)
	}
	if got := receive(t, conn.root); !strings.Contains(got, `"sessionId":"session-1"`) {
		t.Fatal(got)
	}
	conn.mu.Lock()
	target := conn.sessions["session-1"]
	conn.mu.Unlock()
	if w := acpRequest(g, "POST", testPrompt, key, "session-1", "other"); w.Code != 404 {
		t.Fatalf("cross-user access returned %d", w.Code)
	}
	if w := acpRequest(g, "POST", testPrompt, key, "different", "owner"); w.Code != 400 {
		t.Fatalf("mismatched session returned %d", w.Code)
	}
	if w := acpRequest(g, "POST", testPrompt, key, "session-1", "owner"); w.Code != 202 {
		t.Fatalf("prompt returned %d %s", w.Code, w.Body)
	}
	for _, want := range []string{`"text":"First"`, `"sessionUpdate":"tool_call"`, `"sessionUpdate":"tool_call_update"`, `"text":"Last"`, `"stopReason":"end_turn"`} {
		if got := receive(t, target); !strings.Contains(got, want) {
			t.Fatalf("wanted %s, got %s", want, got)
		}
	}
	if len(target.events) != 0 || created.Load() != 1 || prompts.Load() != 1 {
		t.Fatal("duplicate terminal result or native request")
	}
}

func TestEarlyAndRepeatedCancelTargetsNativeAssistant(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stopped := make(chan string, 2)
	native := http.NewServeMux()
	native.HandleFunc("POST /api/v1/agent-chat/session-1", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		close(started)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"response_type\":\"agent_query\",\"data\":{\"assistant_message_id\":\"assistant-1\"}}\n\n")
		select {
		case <-stopped:
			fmt.Fprint(w, "data: {\"response_type\":\"stop\",\"done\":true}\n\n")
		case <-r.Context().Done():
		}
	})
	var calls atomic.Int32
	native.HandleFunc("POST /api/v1/sessions/session-1/stop", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]string
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["message_id"] != "assistant-1" {
			t.Errorf("wrong stop target: %v", body)
		}
		stopped <- body["message_id"]
		w.WriteHeader(http.StatusOK)
	})
	g := New(native)
	key, conn := handshake(t, g)
	target, _ := conn.addSession("session-1")
	if w := acpRequest(g, "POST", testPrompt, key, "session-1", "owner"); w.Code != 202 {
		t.Fatalf("prompt returned %d", w.Code)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("native stream never started")
	}
	for range 2 {
		if w := acpRequest(g, "POST", testCancel, key, "session-1", "owner"); w.Code != 202 {
			t.Fatalf("cancel returned %d", w.Code)
		}
	}
	close(release)
	if got := receive(t, target); !strings.Contains(got, `"stopReason":"cancelled"`) || calls.Load() != 1 {
		t.Fatalf("unexpected cancellation outcome %s, calls=%d", got, calls.Load())
	}
}

func TestExistingSessionRequiresOwner(t *testing.T) {
	native := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, object{"data": object{"id": "session-1", "tenant_id": 7, "user_id": "other"}})
	})
	g := New(native)
	key, conn := handshake(t, g)
	if w := acpRequest(g, "POST", testPrompt, key, "session-1", "owner"); w.Code != 404 {
		t.Fatalf("read-only session was accepted: %d", w.Code)
	}
	if _, err := g.sessionScope(context.Background(), conn, identity{user: "owner", tenant: 7}, "../health"); err == nil {
		t.Fatal("invalid native session path was accepted")
	}
}

func TestPromptSeparatesRejectionPendingInputAndIncompleteStream(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		want        string
	}{
		{"foreign attachment", 400, "application/json", `{"message":"attachment was not found in this session"}`, "attachment was not found"},
		{"native QA conflict", 409, "application/json", `{"message":"another turn is already running in this session"}`, `"status":409`},
		{"pending input", 200, "text/event-stream", "data: {\"response_type\":\"agent_prompt_required\"}\n\n", `"code":-32005`},
		{"early EOF", 200, "text/event-stream", "data: {\"response_type\":\"heartbeat\"}\n\n", `"code":-32002`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			key, conn := handshake(t, g)
			target, _ := conn.addSession("session-1")
			if w := acpRequest(g, "POST", testPrompt, key, "session-1", "owner"); w.Code != 202 {
				t.Fatalf("prompt returned %d", w.Code)
			}
			if got := receive(t, target); !strings.Contains(got, tc.want) {
				t.Fatalf("wanted %s, got %s", tc.want, got)
			}
		})
	}
}
