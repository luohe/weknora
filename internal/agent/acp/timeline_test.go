package acp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReduceAppendsThenSplitsOnKindChange(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "First"})
	r.Apply(SessionUpdate{Kind: "agent_thought_chunk", Text: "Think"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Last"})
	got := r.Items()
	if len(got) != 3 || got[0].Kind != "assistant_message" || got[0].Text != "First" ||
		got[1].Kind != "reasoning" || got[1].Text != "Think" ||
		got[2].Kind != "assistant_message" || got[2].Text != "Last" {
		t.Fatalf("%+v", got)
	}
}

func TestReduceReplacesSameEventID(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Hel", EventID: "e1"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Hello", EventID: "e1", Replace: true})
	if items := r.Items(); len(items) != 1 || items[0].Text != "Hello" {
		t.Fatalf("%+v", items)
	}
}

func TestReduceAppendsSameEventWithoutReplace(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Hel", EventID: "e1"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "lo", EventID: "e1"})
	if items := r.Items(); len(items) != 1 || items[0].Text != "Hello" {
		t.Fatalf("%+v", items)
	}
}

func TestReduceFallbackIDResetsWhenAnotherKindInterrupts(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "A"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: ""})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "B"})
	items := r.Items()
	if len(items) != 1 || items[0].Text != "AB" || items[0].EventID == "" {
		t.Fatalf("%+v", items)
	}
	first := items[0].EventID
	r.Apply(SessionUpdate{Kind: "agent_thought_chunk", Text: ""})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "C"})
	items = r.Items()
	if len(items) != 2 || items[0].Text != "AB" || items[0].EventID != first ||
		items[1].Kind != "assistant_message" || items[1].Text != "C" ||
		items[1].EventID == "" || items[1].EventID == first {
		t.Fatalf("%+v", items)
	}
}

func TestReduceTool(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Before"})
	r.Apply(SessionUpdate{Kind: "tool_call", ToolCallID: "call-1", Title: "Read", Status: "pending", Input: "{\n  \"path\": \"a.txt\"\n}"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "After"})
	r.Apply(SessionUpdate{Kind: "tool_call_update", ToolCallID: "call-1", Title: "Read file", Status: "completed", Text: "file body"})
	items := r.Items()
	if len(items) != 3 ||
		items[0].Kind != "assistant_message" || items[0].Text != "Before" ||
		items[1].Kind != "tool_call" || items[1].ToolCallID != "call-1" || items[1].Title != "Read file" || items[1].Status != "completed" ||
		items[1].Input != "{\n  \"path\": \"a.txt\"\n}" || items[1].Text != "file body" ||
		items[2].Kind != "assistant_message" || items[2].Text != "After" || items[2].EventID == items[0].EventID {
		t.Fatalf("%+v", items)
	}
}

func TestReducePlan(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "plan", Entries: []PlanEntry{{Text: "one", Status: "pending"}}})
	r.Apply(SessionUpdate{Kind: "plan", Entries: []PlanEntry{{Text: "two", Status: "completed"}, {Text: "three", Status: "pending"}}})
	r.Apply(SessionUpdate{Kind: "compaction_update", CompactionID: "cmp-1", Status: "loading"})
	r.Apply(SessionUpdate{Kind: "compaction_update", CompactionID: "cmp-1", Status: "completed"})
	items := r.Items()
	if len(items) != 2 ||
		items[0].Kind != "todo" || items[0].EventID != "acp-plan" || len(items[0].Entries) != 2 || items[0].Entries[0].Text != "two" ||
		items[1].Kind != "compaction" || items[1].EventID != "cmp-1" || items[1].Status != "completed" {
		t.Fatalf("%+v", items)
	}
}

func TestReduceDuplicateTerminal(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Done"})
	r.Apply(SessionUpdate{Kind: "end_turn"})
	r.Apply(SessionUpdate{Kind: "end_turn"})
	items := r.Items()
	if len(items) != 1 || items[0].Kind != "assistant_message" || r.Settled() != "end_turn" {
		t.Fatalf("items=%+v settled=%q", items, r.Settled())
	}
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Next"})
	r.Apply(SessionUpdate{Kind: "end_turn"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Third"})
	items = r.Items()
	if len(items) != 3 || items[1].Text != "Next" || items[1].EventID == items[0].EventID ||
		items[2].Text != "Third" || items[2].EventID == items[1].EventID {
		t.Fatalf("%+v", items)
	}
}

func TestPageJSONUsesLowercaseFields(t *testing.T) {
	plan, err := json.Marshal(PlanEntry{Text: "Read", Status: "pending"})
	if err != nil || !strings.Contains(string(plan), `"text":"Read"`) || !strings.Contains(string(plan), `"status":"pending"`) {
		t.Fatalf("plan %s %v", plan, err)
	}
	permission, err := json.Marshal(PermissionEvent{Kind: "tool_approval_required"})
	if err != nil || !strings.Contains(string(permission), `"kind":"tool_approval_required"`) {
		t.Fatalf("permission %s %v", permission, err)
	}
}
