package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/agent/acp"
	"github.com/Tencent/WeKnora/internal/types"
)

// TimelineHandler is the HTTP edge for the general timeline channel.
// It parses the request and writes SSE or JSON. Turn state stays in acp.Sessions.
type TimelineHandler struct {
	sessions *acp.Sessions
}

// NewTimelineHandler serves the general timeline on top of the native router.
func NewTimelineHandler(router http.Handler) *TimelineHandler {
	return &TimelineHandler{sessions: acp.NewNativeSessions(router)}
}

func generalTimelineEnabled() bool {
	return !strings.EqualFold(os.Getenv("WEKNORA_GENERAL_SESSION_QA_ENABLED"), "false")
}

type timelineCaller struct {
	user     string
	language string
	tenant   uint64
}

func timelineCallerFrom(c *gin.Context) (timelineCaller, bool) {
	caller := types.CallerFromContext(c.Request.Context())
	if caller.UserID == "" || caller.TenantID == 0 || types.PrincipalAuthSourceFromContext(c.Request.Context()) != types.AuthSourceWeb {
		return timelineCaller{}, false
	}
	return timelineCaller{user: caller.UserID, tenant: caller.TenantID, language: c.GetHeader("Accept-Language")}, true
}

func (h *TimelineHandler) reject(c *gin.Context) (timelineCaller, bool) {
	if !generalTimelineEnabled() {
		http.NotFound(c.Writer, c.Request)
		return timelineCaller{}, false
	}
	caller, ok := timelineCallerFrom(c)
	if !ok {
		http.Error(c.Writer, "A signed-in workspace user is required", http.StatusForbidden)
		return timelineCaller{}, false
	}
	return caller, true
}

type timelinePromptBody struct {
	SessionID       string   `json:"sessionId"`
	ClientMessageID string   `json:"clientMessageId"`
	Text            string   `json:"text"`
	AgentID         string   `json:"agentId"`
	SourceTenantID  string   `json:"agentSourceTenantId"`
	AttachmentIDs   []string `json:"attachmentIds"`
}

// Prompt streams one turn as timeline events.
func (h *TimelineHandler) Prompt(c *gin.Context) {
	caller, ok := h.reject(c)
	if !ok {
		return
	}
	var body timelinePromptBody
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if decoder.Decode(&body) != nil || !timelineID(body.SessionID) || !timelineID(body.ClientMessageID) {
		http.Error(c.Writer, "Invalid prompt", http.StatusBadRequest)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	flush := func() { c.Writer.Flush() }
	err := h.sessions.Prompt(c.Request.Context(), caller.user, caller.tenant, caller.language, acp.PromptRequest{
		SessionID: body.SessionID, ClientMessageID: body.ClientMessageID, Text: body.Text,
		AgentID: body.AgentID, SourceTenantID: body.SourceTenantID, AttachmentIDs: body.AttachmentIDs,
	}, func(event acp.HostEvent) {
		writeTimelineEvent(c.Writer, event)
		flush()
	})
	if errors.Is(err, acp.ErrTurnBusy) {
		writeTimelineEvent(c.Writer, acp.HostEvent{RetractClientMessageID: body.ClientMessageID})
		flush()
	}
	if err != nil {
		writeTimelineJSON(c.Writer, "session.error", map[string]string{"type": "session.error", "message": err.Error()})
		flush()
	}
}

// Cancel records a stop for the active turn.
func (h *TimelineHandler) Cancel(c *gin.Context) {
	caller, ok := h.reject(c)
	if !ok {
		return
	}
	var body struct {
		SessionID string `json:"sessionId"`
	}
	if json.NewDecoder(c.Request.Body).Decode(&body) != nil || !timelineID(body.SessionID) {
		http.Error(c.Writer, "Invalid cancel", http.StatusBadRequest)
		return
	}
	if err := h.sessions.Cancel(c.Request.Context(), caller.user, caller.tenant, caller.language, body.SessionID); err != nil {
		http.Error(c.Writer, err.Error(), http.StatusBadGateway)
		return
	}
	c.Status(http.StatusAccepted)
}

// Load returns one page of timeline items. The cursor comes from Host.Load.
func (h *TimelineHandler) Load(c *gin.Context) {
	caller, ok := h.reject(c)
	if !ok {
		return
	}
	sessionID := c.Query("sessionId")
	if !timelineID(sessionID) {
		http.Error(c.Writer, "Invalid session", http.StatusBadRequest)
		return
	}
	items, before, err := h.sessions.Load(c.Request.Context(), caller.user, caller.tenant, caller.language, sessionID, c.Query("before"))
	if err != nil {
		http.Error(c.Writer, err.Error(), http.StatusBadGateway)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": timelineWireItems(items), "before": before})
}

// Events acknowledges the channel. The turn stream is Prompt.
func (h *TimelineHandler) Events(c *gin.Context) {
	if _, ok := h.reject(c); !ok {
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	_, _ = io.WriteString(c.Writer, ": ok\n\n")
}

func timelineID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func writeTimelineEvent(w http.ResponseWriter, event acp.HostEvent) {
	switch {
	case event.Item != nil:
		writeTimelineJSON(w, "timeline.item", map[string]any{"type": "timeline.item", "item": timelineWireItem(*event.Item)})
	case event.RetractClientMessageID != "":
		writeTimelineJSON(w, "timeline.retract", map[string]string{
			"type": "timeline.retract", "clientMessageId": event.RetractClientMessageID,
		})
	case event.Permission != nil:
		writeTimelineJSON(w, "permission", map[string]any{"type": "permission", "permission": event.Permission})
	case event.Terminal != "":
		writeTimelineJSON(w, "turn.settled", map[string]string{"type": "turn.settled", "terminal": event.Terminal})
	}
}

func writeTimelineJSON(w http.ResponseWriter, name string, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, body)
}

func timelineWireItems(items []acp.TimelineItem) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, timelineWireItem(item))
	}
	return out
}

func timelineWireItem(item acp.TimelineItem) map[string]any {
	id := item.EventID
	if id == "" {
		id = item.ClientMessageID
	}
	payload := map[string]any{"kind": item.Kind, "id": id, "text": item.Text}
	if item.ClientMessageID != "" {
		payload["clientMessageId"] = item.ClientMessageID
	}
	if len(item.Files) > 0 {
		payload["files"] = item.Files
	}
	if item.ToolCallID != "" {
		payload["toolCallId"] = item.ToolCallID
	}
	if item.Title != "" {
		payload["title"] = item.Title
	}
	if item.Input != "" {
		payload["input"] = item.Input
	}
	if item.DisplayType != "" {
		payload["displayType"] = item.DisplayType
	}
	if len(item.Data) > 0 {
		payload["data"] = item.Data
	}
	if item.Status != "" {
		payload["status"] = item.Status
	}
	if len(item.Entries) > 0 {
		payload["entries"] = item.Entries
	}
	return payload
}
