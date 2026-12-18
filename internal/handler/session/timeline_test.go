package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Tencent/WeKnora/internal/agent/acp"
	"github.com/Tencent/WeKnora/internal/types"
)

type timelineStubRuntime struct{}

func (timelineStubRuntime) Prompt(context.Context, acp.PromptRequest, func(acp.HostEvent)) error {
	return nil
}
func (timelineStubRuntime) Cancel(context.Context, string, string) error { return nil }
func (timelineStubRuntime) Load(context.Context, string) ([]acp.TimelineItem, error) {
	return nil, nil
}

func TestTimelineHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := &TimelineHandler{sessions: acp.NewSessions(func(string, uint64, string) acp.Runtime {
		return timelineStubRuntime{}
	})}

	t.Run("anonymous", func(t *testing.T) {
		rec := performTimeline(handler.Events, httptest.NewRequest(http.MethodGet, "/api/v1/session-qa/timeline/events", nil))
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			t.Fatalf("status %d", rec.Code)
		}
	})

	t.Run("prompt echoes client message id", func(t *testing.T) {
		body := `{"sessionId":"session-1","clientMessageId":"c1","text":"hello","agentId":"agent-1"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/session-qa/timeline/prompt", strings.NewReader(body))
		ctx := types.WithCaller(req.Context(), types.Caller{UserID: "owner", TenantID: 7})
		req = req.WithContext(types.WithPrincipalAuthSource(ctx, types.AuthSourceWeb))
		req.Header.Set("Content-Type", "application/json")
		rec := performTimeline(handler.Prompt, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
		item := firstTimelineItem(t, rec.Body.String())
		if item["kind"] != "user_message" || item["clientMessageId"] != "c1" {
			t.Fatalf("%s", rec.Body)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		t.Setenv("WEKNORA_GENERAL_SESSION_QA_ENABLED", "false")
		rec := performTimeline(handler.Events, httptest.NewRequest(http.MethodGet, "/api/v1/session-qa/timeline/events", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func performTimeline(handle func(*gin.Context), req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	handle(c)
	return rec
}

func firstTimelineItem(t *testing.T, body string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var payload struct {
			Item map[string]any `json:"item"`
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Item
	}
	t.Fatalf("no timeline item in %s", body)
	return nil
}
