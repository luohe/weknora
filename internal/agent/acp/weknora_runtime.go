package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	modelapi "github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/types"
)

// weknoraRuntime calls the existing native session APIs in-process.
// It acknowledges a prompt only after POST /agent-chat returns 200 text/event-stream.
type weknoraRuntime struct {
	native bridge
	id     identity
}

func (w *weknoraRuntime) Prompt(ctx context.Context, req PromptRequest, emit func(HostEvent)) error {
	query := strings.TrimSpace(req.Text)
	if !validID(req.AgentID) || !validID(req.SessionID) || query == "" {
		return fmt.Errorf("invalid prompt")
	}
	if err := w.requireSmartReasoning(ctx, req); err != nil {
		return err
	}
	payload := object{
		"agent_id": req.AgentID, "agent_enabled": true, "query": query,
		"channel": "web", "attachment_ids": req.AttachmentIDs,
	}
	if req.SourceTenantID != "" {
		tenant, err := parseTenant(req.SourceTenantID)
		if err != nil {
			return err
		}
		payload["agent_source_tenant_id"] = tenant
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := w.native.prompt(ctx, w.id, req.SessionID, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if !streamAcknowledged(resp.StatusCode, resp.Header.Get("Content-Type")) {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("agent chat status %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	emit(HostEvent{Acknowledged: true})
	reader := modelapi.NewSSEReader(resp.Body)
	for {
		event, err := reader.ReadEvent()
		if err != nil {
			return err
		}
		var frame nativeEvent
		if json.Unmarshal(event.Data, &frame) != nil {
			continue
		}
		mapped := MapNativeFrame(frame)
		if mapped.AssistantID != "" {
			emit(HostEvent{AssistantID: mapped.AssistantID})
		}
		if mapped.Permission != nil {
			emit(HostEvent{Permission: mapped.Permission})
		}
		for _, update := range mapped.Updates {
			emit(HostEvent{Update: update})
		}
		if mapped.Terminal != "" {
			emit(HostEvent{Terminal: mapped.Terminal})
			return nil
		}
	}
}

func (w *weknoraRuntime) Cancel(ctx context.Context, sessionID, assistantID string) error {
	res, err := w.native.call(ctx, w.id, "POST", "/api/v1/sessions/"+sessionID+"/stop", object{"message_id": assistantID})
	if err != nil {
		return err
	}
	if res.Status >= 300 {
		return fmt.Errorf("stop status %d", res.Status)
	}
	return nil
}

func (w *weknoraRuntime) Load(ctx context.Context, sessionID string) ([]TimelineItem, error) {
	items, _, err := w.History(ctx, sessionID, "")
	return items, err
}

func (w *weknoraRuntime) History(ctx context.Context, sessionID, before string) ([]TimelineItem, string, error) {
	path := "/api/v1/messages/" + sessionID + "/load?limit=20"
	if before != "" {
		path += "&before_time=" + url.QueryEscape(before)
	}
	res, err := w.native.call(ctx, w.id, "GET", path, nil)
	if err != nil {
		return nil, "", err
	}
	if res.Status >= 300 {
		return nil, "", fmt.Errorf("history status %d", res.Status)
	}
	var payload struct {
		Data []types.Message `json:"data"`
	}
	if err := json.Unmarshal(res.Body, &payload); err != nil {
		return nil, "", err
	}
	cursor := ""
	if len(payload.Data) > 0 && !payload.Data[0].CreatedAt.IsZero() {
		cursor = payload.Data[0].CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return ProjectHistory(payload.Data), cursor, nil
}

func (w *weknoraRuntime) requireSmartReasoning(ctx context.Context, req PromptRequest) error {
	path := "/api/v1/agents/" + req.AgentID
	if req.SourceTenantID != "" {
		path += "?source_tenant_id=" + req.SourceTenantID
	}
	res, err := w.native.call(ctx, w.id, "GET", path, nil)
	if err != nil {
		return err
	}
	if res.Status >= 300 {
		return fmt.Errorf("agent status %d", res.Status)
	}
	var payload struct {
		Data struct {
			Config struct {
				AgentMode string `json:"agent_mode"`
			} `json:"config"`
		} `json:"data"`
	}
	if json.Unmarshal(res.Body, &payload) != nil || payload.Data.Config.AgentMode != string(types.AgentModeSmartReasoning) {
		return fmt.Errorf("a smart-reasoning agent is required")
	}
	return nil
}

func parseTenant(value string) (uint64, error) {
	tenant, err := strconv.ParseUint(value, 10, 64)
	if err != nil || tenant == 0 {
		return 0, fmt.Errorf("invalid agent source workspace")
	}
	return tenant, nil
}
