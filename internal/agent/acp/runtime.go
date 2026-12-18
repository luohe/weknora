package acp

import (
	"context"
	"errors"
	"mime"
	"net/http"
)

// PromptRequest is one turn submitted by the general timeline page.
type PromptRequest struct {
	SessionID       string
	ClientMessageID string
	Text            string
	AgentID         string
	SourceTenantID  string
	AttachmentIDs   []string
}

// HostEvent is one signal from the Host to the page, or from a runtime back to the Host.
// Runtime-only fields are Acknowledged, AssistantID, and Update. The page sees Item,
// RetractClientMessageID, Permission, and Terminal.
type HostEvent struct {
	Item                   *TimelineItem
	RetractClientMessageID string
	Permission             *PermissionEvent
	Terminal               string
	Acknowledged           bool
	AssistantID            string
	Update                 SessionUpdate
}

// Runtime is the Host's private seam. The page never calls it.
type Runtime interface {
	Prompt(ctx context.Context, req PromptRequest, emit func(HostEvent)) error
	Cancel(ctx context.Context, sessionID, assistantID string) error
	Load(ctx context.Context, sessionID string) ([]TimelineItem, error)
}

// OfficialAcpRuntime is the reserved adapter for Claude and Codex.
// v1 does not launch those processes.
type OfficialAcpRuntime struct{}

func (OfficialAcpRuntime) Prompt(context.Context, PromptRequest, func(HostEvent)) error {
	return errors.New("official ACP runtime is not enabled")
}

func (OfficialAcpRuntime) Cancel(context.Context, string, string) error {
	return errors.New("official ACP runtime is not enabled")
}

func (OfficialAcpRuntime) Load(context.Context, string) ([]TimelineItem, error) {
	return nil, errors.New("official ACP runtime is not enabled")
}

// streamAcknowledged reports the WeKnora runtime's ack point:
// POST /agent-chat returned 200 with a text/event-stream body.
func streamAcknowledged(status int, contentType string) bool {
	if status != http.StatusOK {
		return false
	}
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && media == "text/event-stream"
}
