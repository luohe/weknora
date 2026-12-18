package acp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	modelapi "github.com/Tencent/WeKnora/internal/models/api"
)

type promptParams struct {
	SessionID string `json:"sessionId"`
	Prompt    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"prompt"`
	Meta struct {
		WeKnora struct {
			AgentID        string   `json:"agentId"`
			SourceTenantID string   `json:"agentSourceTenantId"`
			AttachmentIDs  []string `json:"attachmentIds"`
		} `json:"weknora"`
	} `json:"_meta"`
}

func (p promptParams) nativeBody() ([]byte, *rpcError) {
	meta := p.Meta.WeKnora
	if !validID(meta.AgentID) {
		return nil, invalidParams("Select a native smart-reasoning Agent")
	}
	var text []string
	for _, block := range p.Prompt {
		if block.Type != "text" {
			return nil, invalidParams("Only text content blocks are supported")
		}
		text = append(text, block.Text)
	}
	query := strings.TrimSpace(strings.Join(text, "\n"))
	if query == "" {
		return nil, invalidParams("A text prompt is required")
	}
	body := object{"agent_id": meta.AgentID, "agent_enabled": true, "query": query, "channel": "web", "attachment_ids": meta.AttachmentIDs}
	if meta.SourceTenantID != "" {
		value, err := strconv.ParseUint(meta.SourceTenantID, 10, 64)
		if err != nil || value == 0 {
			return nil, invalidParams("Invalid Agent source workspace")
		}
		body["agent_source_tenant_id"] = value
	}
	encoded, _ := json.Marshal(body)
	return encoded, nil
}

func (g *Gateway) post(w http.ResponseWriter, r *http.Request, conn *connection, id identity, req rpcRequest) {
	root := conn.root
	var p promptParams
	switch req.Method {
	case "session/new":
		var params struct {
			Cwd string            `json:"cwd"`
			MCP []json.RawMessage `json:"mcpServers"`
		}
		if len(req.ID) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Cwd == "" || len(params.MCP) != 0 {
			writeJSON(w, 400, reply(req, nil, invalidParams("A working directory and an empty MCP server list are required")))
			return
		}
		// The native workspace configuration determines sandbox and tools.
		// A client cwd is never used as a server-side path.
		w.WriteHeader(http.StatusAccepted)
		go g.create(conn, id, req)
		return
	case "session/prompt", "session/cancel":
		if json.Unmarshal(req.Params, &p) != nil || !validID(p.SessionID) || r.Header.Get(sessionHeader) != p.SessionID {
			writeJSON(w, 400, reply(req, nil, invalidParams("ACP session header and sessionId must match")))
			return
		}
	default:
		w.WriteHeader(http.StatusAccepted)
		if len(req.ID) != 0 {
			send(conn.ctx, root, reply(req, nil, &rpcError{Code: -32601, Message: "Method not found"}))
		}
		return
	}
	s, failure := g.sessionScope(r.Context(), conn, id, p.SessionID)
	if failure != nil {
		writeJSON(w, 404, reply(req, nil, failure))
		return
	}
	if req.Method == "session/cancel" {
		if len(req.ID) != 0 {
			writeJSON(w, 400, reply(req, nil, invalidParams("session/cancel is a notification")))
			return
		}
		s.mu.Lock()
		run := s.run
		s.mu.Unlock()
		if run != nil {
			run.requestStop()
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	body, failure := p.nativeBody()
	if failure != nil || len(req.ID) == 0 {
		if failure == nil {
			failure = invalidParams("session/prompt requires a request ID")
		}
		writeJSON(w, 400, reply(req, nil, failure))
		return
	}
	s.mu.Lock()
	if s.run != nil {
		s.mu.Unlock()
		writeJSON(w, 409, reply(req, nil, nativeFailure(409, []byte(`{"message":"A prompt is already running in this session"}`))))
		return
	}
	ctx, cancel := context.WithCancel(conn.ctx)
	run := &turn{gateway: g, ctx: ctx, cancel: cancel, id: id, session: p.SessionID, scope: s}
	s.run = run
	s.mu.Unlock()
	w.WriteHeader(http.StatusAccepted)
	go func() {
		defer cancel()
		result, failure := run.execute(body)
		s.mu.Lock()
		send(conn.ctx, s, reply(req, result, failure))
		s.run = nil
		s.mu.Unlock()
	}()
}

func (g *Gateway) create(conn *connection, id identity, req rpcRequest) {
	ctx, cancel := context.WithTimeout(conn.ctx, 15*time.Second)
	defer cancel()
	res, err := g.native.call(ctx, id, "POST", "/api/v1/sessions", object{})
	var failure *rpcError
	var result object
	switch {
	case err != nil:
		failure = &rpcError{Code: -32000, Message: "Could not create a native session"}
	case res.Status != http.StatusCreated:
		failure = nativeFailure(res.Status, res.Body)
	default:
		session, err := createdSession(res)
		if err != nil {
			failure = &rpcError{Code: -32000, Message: "Native session ID is unavailable"}
		} else {
			_, failure = conn.addSession(session)
			result = object{"sessionId": session}
		}
	}
	send(conn.ctx, conn.root, reply(req, result, failure))
}

type turn struct {
	gateway *Gateway
	id      identity
	session string
	scope   *scope
	ctx     context.Context
	cancel  context.CancelFunc

	mu                           sync.Mutex
	assistant                    string
	wantStop, stopSent, finished bool
	stopTimeout                  bool
}

func (t *turn) requestStop() {
	t.mu.Lock()
	if !t.finished && !t.wantStop {
		t.wantStop = true
		time.AfterFunc(12*time.Second, func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if !t.finished {
				t.stopTimeout = true
				t.cancel()
			}
		})
	}
	t.dispatchStop()
	t.mu.Unlock()
}

// dispatchStop is called under mu. Capture the assistant ID before leaving
// this turn; a delayed request can only reference this persisted message.
func (t *turn) dispatchStop() {
	if t.finished || !t.wantStop || t.stopSent || t.assistant == "" {
		return
	}
	t.stopSent = true
	messageID := t.assistant
	go func() {
		ctx, cancel := context.WithTimeout(t.ctx, 10*time.Second)
		defer cancel()
		_, _ = t.gateway.native.call(ctx, t.id, "POST", "/api/v1/sessions/"+t.session+"/stop", object{"message_id": messageID})
	}()
}

type nativeEvent struct {
	Type    string `json:"response_type"`
	Content string `json:"content"`
	Done    bool   `json:"done"`
	Data    struct {
		AssistantID string          `json:"assistant_message_id"`
		EventID     string          `json:"event_id"`
		Replace     bool            `json:"replace"`
		ToolID      string          `json:"tool_call_id"`
		ToolName    string          `json:"tool_name"`
		Hint        string          `json:"hint"`
		Arguments   json.RawMessage `json:"arguments"`
		Success     *bool           `json:"success"`
		Final       string          `json:"final_content"`
		Error       string          `json:"error"`
		Suspended   json.RawMessage `json:"suspended"`
		Output      string          `json:"output"`
		Summary     string          `json:"summary"`
		Round       int             `json:"round"`
	} `json:"data"`
	RawData json.RawMessage `json:"-"`
}

func (e *nativeEvent) UnmarshalJSON(body []byte) error {
	type plain nativeEvent
	var decoded plain
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	*e = nativeEvent(decoded)
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	e.RawData = append(json.RawMessage(nil), envelope.Data...)
	return nil
}

func (t *turn) execute(body []byte) (result object, failure *rpcError) {
	defer func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.finished = true
		if t.stopTimeout && result == nil {
			failure = &rpcError{Code: -32004, Message: "Stop could not be confirmed"}
		}
	}()
	resp, err := t.gateway.native.prompt(t.ctx, t.id, t.session, body)
	if err != nil {
		return nil, streamEnded()
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") || resp.StatusCode != 200 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, nativeFailure(resp.StatusCode, body)
	}
	stop := context.AfterFunc(t.ctx, func() { _ = resp.Body.Close() })
	defer stop()
	reader := modelapi.NewSSEReader(resp.Body)
	hasAnswer := false
	for {
		event, err := reader.ReadEvent()
		if err != nil {
			return nil, streamEnded()
		}
		var frame nativeEvent
		if json.Unmarshal(event.Data, &frame) != nil {
			return nil, streamEnded()
		}
		switch frame.Type {
		case "agent_query":
			if validID(frame.Data.AssistantID) {
				t.mu.Lock()
				t.assistant = frame.Data.AssistantID
				t.dispatchStop()
				t.mu.Unlock()
			}
		case "answer", "progress":
			if frame.Type == "progress" && frame.Data.EventID != "" {
				frame.Data.Replace = true
			}
			if frame.Content != "" || frame.Data.Replace {
				hasAnswer = hasAnswer || frame.Type == "answer"
				if !t.answer(frame) {
					return nil, streamEnded()
				}
			}
		case "tool_call", "tool_result":
			if update := toolUpdate(frame); update != nil && !t.update(update) {
				return nil, streamEnded()
			}
		case "tool_approval_required", "agent_prompt_required", "mcp_oauth_required", "run_suspended", "install_prompt":
			return nil, actionRequired()
		case "stop":
			return object{"stopReason": "cancelled"}, nil
		case "error":
			if frame.Done {
				return nil, &rpcError{Code: -32003, Message: "Native Agent execution failed"}
			}
		case "complete":
			if len(frame.Data.Suspended) != 0 && string(frame.Data.Suspended) != "null" {
				return nil, actionRequired()
			}
			if frame.Data.Error != "" {
				return nil, &rpcError{Code: -32003, Message: "Native Agent execution failed"}
			}
			if !hasAnswer && frame.Data.Final != "" {
				frame.Content = frame.Data.Final
				if !t.answer(frame) {
					return nil, streamEnded()
				}
			}
			return object{"stopReason": "end_turn"}, nil
		}
	}
}

func streamEnded() *rpcError {
	return &rpcError{Code: -32002, Message: "The answer stream ended before a final status"}
}

func actionRequired() *rpcError {
	return &rpcError{Code: -32005, Message: "Continue this interaction in native Session QA"}
}

func (t *turn) update(update object) bool {
	return send(t.ctx, t.scope, object{"jsonrpc": "2.0", "method": "session/update", "params": object{
		"sessionId": t.session, "update": update,
	}})
}

func (t *turn) answer(frame nativeEvent) bool {
	return t.update(object{
		"sessionUpdate": "agent_message_chunk",
		"content":       object{"type": "text", "text": frame.Content},
		"_meta":         object{"weknora": object{"eventId": frame.Data.EventID, "replace": frame.Data.Replace}},
	})
}

func toolUpdate(frame nativeEvent) object {
	if frame.Data.ToolID == "" {
		return nil
	}
	if frame.Type == "tool_call" {
		title := frame.Data.ToolName
		if frame.Data.Hint != "" {
			title = frame.Data.Hint
		}
		if title == "" {
			title = "Tool"
		}
		return object{"sessionUpdate": "tool_call", "toolCallId": frame.Data.ToolID, "title": title, "status": "in_progress"}
	}
	status := "completed"
	if frame.Data.Success != nil && !*frame.Data.Success {
		status = "failed"
	}
	update := object{"sessionUpdate": "tool_call_update", "toolCallId": frame.Data.ToolID, "status": status}
	if frame.Data.ToolName != "" {
		update["title"] = frame.Data.ToolName
	}
	return update
}
