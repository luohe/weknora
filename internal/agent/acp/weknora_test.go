package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/agent/operations"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestMapNativeFrame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		raw        string
		updates    []SessionUpdate
		permission string
		assistant  string
		terminal   string
	}{
		{
			name:    "answer chunk",
			raw:     `{"response_type":"answer","content":"Hel","data":{"event_id":"a1"}}`,
			updates: []SessionUpdate{{Kind: "agent_message_chunk", Text: "Hel", EventID: "a1"}},
		},
		{
			name: "answer replace",
			raw:  `{"response_type":"answer","content":"Hello","data":{"event_id":"e1","replace":true}}`,
			updates: []SessionUpdate{{
				Kind: "agent_message_chunk", Text: "Hello", EventID: "e1", Replace: true,
			}},
		},
		{
			name: "progress replaces its event",
			raw:  `{"response_type":"progress","content":"Now","data":{"event_id":"p1"}}`,
			updates: []SessionUpdate{{
				Kind: "agent_message_chunk", Text: "Now", EventID: "p1", Replace: true,
			}},
		},
		{
			name:    "progress without id is thought",
			raw:     `{"response_type":"progress","content":"step"}`,
			updates: []SessionUpdate{{Kind: "agent_thought_chunk", Text: "step"}},
		},
		{
			name:    "thinking",
			raw:     `{"response_type":"thinking","content":"hmm","data":{"event_id":"th1"}}`,
			updates: []SessionUpdate{{Kind: "agent_thought_chunk", Text: "hmm", EventID: "th1"}},
		},
		{
			name:       "approval is permission",
			raw:        `{"response_type":"tool_approval_required"}`,
			permission: "tool_approval_required",
		},
		{name: "incomplete error", raw: `{"response_type":"error","done":false,"content":"blip"}`},
		{name: "terminal error", raw: `{"response_type":"error","done":true,"content":"failed"}`, terminal: "error",
			updates: []SessionUpdate{{Kind: "notification", Text: "failed", Status: "error"}}},
		{
			name:      "agent query keeps assistant id",
			raw:       `{"response_type":"agent_query","data":{"assistant_message_id":"m1"}}`,
			assistant: "m1",
		},
		{
			name:       "suspended complete is permission",
			raw:        `{"response_type":"complete","data":{"suspended":{"kind":"approval"},"final_content":"hidden"}}`,
			permission: "suspended",
		},
		{
			name:     "complete failure",
			raw:      `{"response_type":"complete","data":{"error":"save failed"}}`,
			terminal: "error",
			updates:  []SessionUpdate{{Kind: "notification", Text: "save failed", Status: "error"}},
		},
		{
			name:     "complete backfills when final content is present",
			raw:      `{"response_type":"complete","data":{"final_content":"saved"}}`,
			updates:  []SessionUpdate{{Kind: "agent_message_chunk", Text: "saved", Backfill: true}},
			terminal: "end_turn",
		},
		{name: "stop", raw: `{"response_type":"stop"}`, terminal: "cancelled"},
		{name: "heartbeat", raw: `{"response_type":"heartbeat"}`},
		{name: "session title", raw: `{"response_type":"session_title","content":"Title"}`},
		{
			name: "tool call",
			raw:  `{"response_type":"tool_call","data":{"tool_call_id":"c1","tool_name":"read","hint":"Read a","arguments":{"path":"a.txt"}}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call", ToolCallID: "c1", Title: "Read a", Status: "in_progress", Input: "{\n  \"path\": \"a.txt\"\n}",
			}},
		},
		{
			name: "tool result",
			raw:  `{"response_type":"tool_result","content":"ok","data":{"tool_call_id":"c1","success":true}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call_update", ToolCallID: "c1", Status: "completed", Text: "ok",
			}},
		},
		{
			name: "tool result prefers data output",
			raw:  `{"response_type":"tool_result","data":{"tool_call_id":"c1","success":true,"output":"saved body"}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call_update", ToolCallID: "c1", Status: "completed", Text: "saved body",
			}},
		},
		{
			name: "tool result keeps a display payload",
			raw:  `{"response_type":"tool_result","data":{"tool_call_id":"c1","success":true,"output":"saved body","display_type":"web_search_results","results":[{"title":"A"}]}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call_update", ToolCallID: "c1", Status: "completed", Text: "saved body",
				DisplayType: "web_search_results",
				Data:        map[string]any{"display_type": "web_search_results", "results": []any{map[string]any{"title": "A"}}},
			}},
		},
		{
			name: "failed tool",
			raw:  `{"response_type":"tool_result","content":"no","data":{"tool_call_id":"c1","success":false}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call_update", ToolCallID: "c1", Status: "failed", Text: "no",
			}},
		},
		{
			name: "command output stays open",
			raw:  `{"response_type":"command_output","data":{"tool_call_id":"c1","output":"line"}}`,
			updates: []SessionUpdate{{
				Kind: "tool_call_update", ToolCallID: "c1", Status: "in_progress", Text: "line",
			}},
		},
		{
			name: "compaction",
			raw:  `{"response_type":"context_compacted","data":{"round":2,"summary":"earlier"}}`,
			updates: []SessionUpdate{{
				Kind: "compaction_update", CompactionID: "context:2", Status: "completed", Text: "earlier",
			}},
		},
		{
			name: "run suspended is not a terminal",
			raw:  `{"response_type":"run_suspended","content":"waiting"}`,
			updates: []SessionUpdate{{
				Kind: "notification", Text: "waiting", Status: "run_suspended",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var frame nativeEvent
			if err := json.Unmarshal([]byte(tt.raw), &frame); err != nil {
				t.Fatal(err)
			}
			got := MapNativeFrame(frame)
			if tt.permission == "" && got.Permission != nil {
				t.Fatalf("permission %#v", got.Permission)
			}
			if tt.permission != "" && (got.Permission == nil || got.Permission.Kind != tt.permission) {
				t.Fatalf("permission %#v", got.Permission)
			}
			if got.AssistantID != tt.assistant || got.Terminal != tt.terminal || !reflect.DeepEqual(got.Updates, tt.updates) {
				t.Fatalf("got assistant=%q terminal=%q updates=%#v", got.AssistantID, got.Terminal, got.Updates)
			}
			if got.Permission != nil && len(got.Updates) != 0 {
				t.Fatalf("permission leaked into updates: %#v", got.Updates)
			}
		})
	}
}

func TestWeKnoraRuntimeAcksOnlyEventStream(t *testing.T) {
	var prompts int
	native := http.NewServeMux()
	native.HandleFunc("GET /api/v1/agents/agent-1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"config":{"agent_mode":"smart-reasoning"}}}`)
	})
	native.HandleFunc("POST /api/v1/agent-chat/session-1", func(w http.ResponseWriter, r *http.Request) {
		prompts++
		http.Error(w, "busy", http.StatusConflict)
	})
	runtime := testRuntime(native)
	acked := false
	err := runtime.Prompt(context.Background(), PromptRequest{
		SessionID: "session-1", ClientMessageID: "c1", Text: "hello", AgentID: "agent-1",
	}, func(event HostEvent) {
		if event.Acknowledged {
			acked = true
		}
	})
	if err == nil || acked || prompts != 1 {
		t.Fatalf("err=%v acked=%v prompts=%d", err, acked, prompts)
	}

	native = http.NewServeMux()
	native.HandleFunc("GET /api/v1/agents/agent-1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"config":{"agent_mode":"quick-answer"}}}`)
	})
	native.HandleFunc("POST /api/v1/agent-chat/session-1", func(http.ResponseWriter, *http.Request) {
		t.Error("non-smart agent reached agent-chat")
	})
	err = testRuntime(native).Prompt(context.Background(), PromptRequest{
		SessionID: "session-1", ClientMessageID: "c1", Text: "hello", AgentID: "agent-1",
	}, func(HostEvent) {})
	if err == nil {
		t.Fatal("expected smart-reasoning rejection")
	}
}

func testRuntime(router http.Handler) *weknoraRuntime {
	dispatcher := operations.NewHandlerDispatcher()
	dispatcher.Bind(router)
	return &weknoraRuntime{native: bridge{router: router, dispatch: dispatcher}, id: identity{user: "owner", tenant: 7}}
}

func TestProjectHistory(t *testing.T) {
	success := true
	messages := []types.Message{
		{ID: "user-1", Role: "user", Content: "Read this", Attachments: types.MessageAttachments{{FileName: "a.pdf"}}},
		{ID: "assistant-1", Role: "assistant", Content: "Final", AgentSteps: types.AgentSteps{{
			Progress: "Checking",
			ToolCalls: []types.ToolCall{{
				ID: "tool-1", Name: "Search", Args: map[string]interface{}{"q": "notes"},
				Result: &types.ToolResult{Success: success, Output: "ok", Data: map[string]interface{}{
					"display_type": "search_results", "count": 1,
				}},
			}},
		}}},
	}
	first := ProjectHistory(messages)
	second := ProjectHistory(messages)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("projection is not stable\n%#v\n%#v", first, second)
	}
	if len(first) != 4 ||
		first[0].Kind != "user_message" || first[0].EventID != "user-1" || first[0].Text != "Read this" ||
		(first[1].Kind != "reasoning" && first[1].Kind != "assistant_message") || first[1].Text != "Checking" ||
		first[2].Kind != "tool_call" || first[2].ToolCallID != "tool-1" || first[2].Title != "Search" ||
		first[2].Text != "ok" || first[2].Input != "{\n  \"q\": \"notes\"\n}" ||
		first[2].DisplayType != "search_results" || first[2].Data["count"] != 1 ||
		first[3].Kind != "assistant_message" || first[3].Text != "Final" || first[3].EventID != "assistant-1" {
		t.Fatalf("%#v", first)
	}
	for _, item := range first {
		if strings.HasPrefix(item.EventID, "agent_message_chunk:") || strings.HasPrefix(item.EventID, "agent_thought_chunk:") {
			t.Fatalf("fallback id %s", item.EventID)
		}
	}
}
