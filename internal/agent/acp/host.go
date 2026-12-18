package acp

import (
	"context"
	"errors"
	"reflect"
	"sync"
)

// ErrTurnBusy is returned when Prompt is called while this host already has a turn.
// The second call does not echo a bubble and does not touch the running turn.
var ErrTurnBusy = errors.New("a turn is already running")

// Host runs one general timeline session. The page only sees timeline items,
// retractions, permission events, and turn terminals.
type Host struct {
	rt        Runtime
	reduce    *Reducer
	mu        sync.Mutex
	session   string
	turn      bool
	assistant string
	wantStop  bool
	stopSent  bool
}

// NewHost binds a runtime. The page supplies events through Prompt.
func NewHost(rt Runtime) *Host {
	return &Host{rt: rt, reduce: NewReducer()}
}

// Prompt echoes the user item, then asks the runtime to run the turn.
// A failure before the runtime acknowledges retracts that item.
// A failure after acknowledgement leaves the item in place.
func (h *Host) Prompt(ctx context.Context, req PromptRequest, emit func(HostEvent)) error {
	h.mu.Lock()
	if h.turn {
		h.mu.Unlock()
		return ErrTurnBusy
	}
	h.session = req.SessionID
	h.turn = true
	h.assistant = ""
	h.wantStop = false
	h.stopSent = false
	h.mu.Unlock()
	defer h.finishTurn()

	user := TimelineItem{Kind: "user_message", Text: req.Text, ClientMessageID: req.ClientMessageID}
	emit(HostEvent{Item: &user})

	acked := false
	answered := false
	open := true
	err := h.rt.Prompt(ctx, req, func(event HostEvent) {
		if event.Acknowledged {
			acked = true
		}
		if event.AssistantID != "" {
			h.noteAssistant(ctx, event.AssistantID)
		}
		if event.Permission != nil {
			emit(HostEvent{Permission: event.Permission})
		}
		if event.Update.Kind != "" && !(event.Update.Backfill && answered) {
			open = true
			if event.Update.Kind == "agent_message_chunk" && !event.Update.Backfill && event.Update.Text != "" {
				answered = true
			}
			h.emitUpdate(emit, event.Update)
		}
		if event.Terminal != "" && open {
			open = false
			h.emitUpdate(emit, SessionUpdate{Kind: event.Terminal})
			emit(HostEvent{Terminal: event.Terminal})
		}
	})
	if err != nil && !acked {
		emit(HostEvent{RetractClientMessageID: req.ClientMessageID})
	}
	return err
}

// Load rebuilds timeline items from the runtime. A paged runtime supplies the cursor.
func (h *Host) Load(ctx context.Context, sessionID, before string) ([]TimelineItem, string, error) {
	if history, ok := h.rt.(pagedHistory); ok {
		return history.History(ctx, sessionID, before)
	}
	items, err := h.rt.Load(ctx, sessionID)
	return items, "", err
}

type pagedHistory interface {
	History(ctx context.Context, sessionID, before string) ([]TimelineItem, string, error)
}

// Cancel records a stop for the active turn. The runtime is called once,
// and only after that turn's assistant message id is known.
func (h *Host) Cancel(ctx context.Context, sessionID string) error {
	h.mu.Lock()
	if !h.turn || h.session != sessionID || h.stopSent {
		h.mu.Unlock()
		return nil
	}
	h.wantStop = true
	if h.assistant == "" {
		h.mu.Unlock()
		return nil
	}
	h.stopSent = true
	assistant := h.assistant
	h.mu.Unlock()
	return h.rt.Cancel(ctx, sessionID, assistant)
}

func (h *Host) noteAssistant(ctx context.Context, assistantID string) {
	h.mu.Lock()
	h.assistant = assistantID
	if !h.turn || !h.wantStop || h.stopSent {
		h.mu.Unlock()
		return
	}
	h.stopSent = true
	session := h.session
	h.mu.Unlock()
	_ = h.rt.Cancel(ctx, session, assistantID)
}

func (h *Host) finishTurn() {
	h.mu.Lock()
	h.turn = false
	h.wantStop = false
	h.assistant = ""
	h.stopSent = false
	h.mu.Unlock()
}

func (h *Host) emitUpdate(emit func(HostEvent), update SessionUpdate) {
	before := h.reduce.Items()
	h.reduce.Apply(update)
	after := h.reduce.Items()
	for i := range after {
		if i < len(before) && reflect.DeepEqual(before[i], after[i]) {
			continue
		}
		item := after[i]
		emit(HostEvent{Item: &item})
	}
}
