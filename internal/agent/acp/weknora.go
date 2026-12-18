package acp

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Tencent/WeKnora/internal/types"
)

// ProjectHistory rebuilds a timeline from saved messages.
// One stored step becomes one update. Chunk boundaries from the live stream are not reconstructed.
func ProjectHistory(messages []types.Message) []TimelineItem {
	reduce := NewReducer()
	var items []TimelineItem
	flush := func() {
		items = append(items, reduce.Items()...)
		reduce = NewReducer()
	}
	for _, message := range messages {
		if message.Role == "user" {
			flush()
			var files []string
			for _, file := range message.Attachments {
				if file.FileName != "" {
					files = append(files, file.FileName)
				}
			}
			items = append(items, TimelineItem{
				Kind: "user_message", Text: message.Content, EventID: message.ID,
				ClientMessageID: message.ID, Files: files,
			})
			continue
		}
		if message.Role != "assistant" {
			continue
		}
		for index, step := range message.AgentSteps {
			switch {
			case step.Progress != "" && step.ProgressEventID != "":
				reduce.Apply(SessionUpdate{
					Kind: "agent_message_chunk", Text: step.Progress, EventID: step.ProgressEventID, Replace: true,
				})
			case step.Progress != "":
				reduce.Apply(SessionUpdate{
					Kind: "agent_thought_chunk", Text: step.Progress,
					EventID: fmt.Sprintf("%s:step:%d:progress", message.ID, index),
				})
			case step.Thought != "" && step.Thought != message.Content:
				reduce.Apply(SessionUpdate{
					Kind: "agent_thought_chunk", Text: step.Thought,
					EventID: fmt.Sprintf("%s:step:%d:thought", message.ID, index),
				})
			}
			for _, tool := range step.ToolCalls {
				status := ""
				if tool.Result != nil {
					status = "failed"
					if tool.Result.Success {
						status = "completed"
					}
				}
				id := tool.ID
				if id == "" {
					id = fmt.Sprintf("%s:step:%d:%s", message.ID, index, tool.Name)
				}
				text := ""
				if tool.Result != nil {
					text = tool.Result.Output
					if text == "" {
						text = tool.Result.Error
					}
				}
				display, data := toolView(tool.Result)
				reduce.Apply(SessionUpdate{
					Kind: "tool_call", ToolCallID: id, Title: tool.Name, Status: status,
					Input: formatArgs(tool.Args), Text: text, DisplayType: display, Data: data,
				})
			}
		}
		if message.Content != "" {
			reduce.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: message.Content, EventID: message.ID})
		}
	}
	flush()
	return items
}

// PermissionEvent is an approval, prompt, or suspension shown outside the timeline.
type PermissionEvent struct {
	Kind string `json:"kind"`
}

// MapResult is one native SSE frame after it has been normalized.
// Permission is never also present in Updates.
type MapResult struct {
	Updates     []SessionUpdate
	Permission  *PermissionEvent
	AssistantID string
	Terminal    string // "", "end_turn", "cancelled", "error"
}

// MapNativeFrame converts one WeKnora SSE frame into session updates.
// A final_content chunk is marked Backfill so the runtime can drop it when an
// answer was already streamed. This function does not remember earlier frames.
func MapNativeFrame(frame nativeEvent) MapResult {
	switch frame.Type {
	case "answer":
		return textUpdate("agent_message_chunk", frame, frame.Data.Replace && frame.Data.EventID != "")
	case "progress":
		if frame.Data.EventID != "" {
			return textUpdate("agent_message_chunk", frame, true)
		}
		return textUpdate("agent_thought_chunk", frame, false)
	case "thinking":
		return textUpdate("agent_thought_chunk", frame, false)
	case "tool_call":
		return toolCallUpdate(frame)
	case "tool_result":
		return toolResultUpdate(frame)
	case "command_output":
		return commandOutputUpdate(frame)
	case "tool_approval_required", "agent_prompt_required", "mcp_oauth_required", "install_prompt":
		return MapResult{Permission: &PermissionEvent{Kind: frame.Type}}
	case "run_suspended", "run_resumed":
		return MapResult{Updates: []SessionUpdate{notice(frame)}}
	case "context_compacted":
		id := "context"
		if frame.Data.Round > 0 {
			id = fmt.Sprintf("context:%d", frame.Data.Round)
		}
		return MapResult{Updates: []SessionUpdate{{
			Kind: "compaction_update", CompactionID: id, Status: "completed", Text: frame.Data.Summary,
		}}}
	case "agent_query":
		id := frame.Data.AssistantID
		if !validID(id) {
			id = ""
		}
		return MapResult{AssistantID: id}
	case "complete":
		return mapComplete(frame)
	case "stop":
		return MapResult{Terminal: "cancelled"}
	case "error":
		if !frame.Done {
			return MapResult{}
		}
		return failure(frame.Content)
	default:
		return MapResult{}
	}
}

func textUpdate(kind string, frame nativeEvent, replace bool) MapResult {
	if frame.Content == "" && !replace {
		return MapResult{}
	}
	return MapResult{Updates: []SessionUpdate{{
		Kind: kind, Text: frame.Content, EventID: frame.Data.EventID, Replace: replace,
	}}}
}

func mapComplete(frame nativeEvent) MapResult {
	if permissionPending(frame.Data.Suspended) {
		return MapResult{Permission: &PermissionEvent{Kind: "suspended"}}
	}
	if frame.Data.Error != "" {
		return failure(frame.Data.Error)
	}
	result := MapResult{Terminal: "end_turn"}
	if frame.Data.Final != "" {
		result.Updates = []SessionUpdate{{
			Kind: "agent_message_chunk", Text: frame.Data.Final, Backfill: true,
		}}
	}
	return result
}

func permissionPending(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func failure(text string) MapResult {
	result := MapResult{Terminal: "error"}
	if text != "" {
		result.Updates = []SessionUpdate{{Kind: "notification", Text: text, Status: "error"}}
	}
	return result
}

func toolCallUpdate(frame nativeEvent) MapResult {
	if frame.Data.ToolID == "" {
		return MapResult{}
	}
	title := frame.Data.ToolName
	if frame.Data.Hint != "" {
		title = frame.Data.Hint
	}
	if title == "" {
		title = "Tool"
	}
	return MapResult{Updates: []SessionUpdate{{
		Kind: "tool_call", ToolCallID: frame.Data.ToolID, Title: title, Status: "in_progress",
		Input: formatToolInput(frame.Data.Arguments),
	}}}
}

func toolResultUpdate(frame nativeEvent) MapResult {
	if frame.Data.ToolID == "" {
		return MapResult{}
	}
	status := "completed"
	if frame.Data.Success != nil && !*frame.Data.Success {
		status = "failed"
	}
	text := frame.Data.Output
	if text == "" {
		text = frame.Content
	}
	if text == "" {
		text = frame.Data.Error
	}
	display, data := toolViewFromRaw(frame.RawData)
	update := SessionUpdate{
		Kind: "tool_call_update", ToolCallID: frame.Data.ToolID, Status: status, Text: text,
		DisplayType: display, Data: data,
	}
	if frame.Data.ToolName != "" {
		update.Title = frame.Data.ToolName
	}
	return MapResult{Updates: []SessionUpdate{update}}
}

func commandOutputUpdate(frame nativeEvent) MapResult {
	if frame.Data.ToolID == "" {
		return MapResult{}
	}
	return MapResult{Updates: []SessionUpdate{{
		Kind: "tool_call_update", ToolCallID: frame.Data.ToolID, Status: "in_progress", Text: frame.Data.Output,
	}}}
}

func notice(frame nativeEvent) SessionUpdate {
	return SessionUpdate{Kind: "notification", Text: frame.Content, Status: frame.Type}
}

func formatToolInput(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}")) {
		return ""
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, trimmed, "", "  "); err != nil {
		return string(trimmed)
	}
	return pretty.String()
}

func toolView(result *types.ToolResult) (string, map[string]any) {
	if result == nil {
		return "", nil
	}
	return toolViewMap(result.Data)
}

func toolViewFromRaw(raw json.RawMessage) (string, map[string]any) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", nil
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil {
		return "", nil
	}
	return toolViewMap(data)
}

func toolViewMap(data map[string]any) (string, map[string]any) {
	if len(data) == 0 {
		return "", nil
	}
	display, _ := data["display_type"].(string)
	if display == "" {
		return "", nil
	}
	view := make(map[string]any, len(data))
	for key, value := range data {
		switch key {
		case "tool_call_id", "tool_name", "success", "error", "duration_ms", "output", "arguments":
			continue
		default:
			view[key] = value
		}
	}
	return display, view
}

func formatArgs(args map[string]interface{}) string {
	if len(args) == 0 {
		return ""
	}
	body, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return formatToolInput(body)
}
