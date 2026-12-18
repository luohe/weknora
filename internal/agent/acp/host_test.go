package acp

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestHostPromptRetractsBeforeAck(t *testing.T) {
	fake := &fakeRuntime{err: errors.New("validation failed")}
	var events []HostEvent
	fake.prompt = func(context.Context, PromptRequest, func(HostEvent)) error {
		if len(events) != 1 || events[0].Item == nil || events[0].Item.ClientMessageID != "c1" {
			t.Fatalf("echo before runtime: %+v", events)
		}
		return fake.err
	}
	host := NewHost(fake)
	err := host.Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c1", Text: "hello",
	}, func(event HostEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, fake.err) {
		t.Fatalf("err=%v", err)
	}
	if len(events) != 2 || events[0].Item == nil || events[0].Item.Kind != "user_message" ||
		events[0].Item.Text != "hello" || events[0].Item.ClientMessageID != "c1" ||
		events[0].RetractClientMessageID != "" || events[1].RetractClientMessageID != "c1" || events[1].Item != nil {
		t.Fatalf("%+v", events)
	}
	if fake.prompts != 1 || fake.cancels != 0 || fake.loads != 0 {
		t.Fatalf("prompts=%d cancels=%d loads=%d", fake.prompts, fake.cancels, fake.loads)
	}
}

func TestHostPromptKeepsBubbleOnConflict(t *testing.T) {
	conflict := errors.New("409")
	fake := &fakeRuntime{}
	fake.prompt = func(_ context.Context, _ PromptRequest, emit func(HostEvent)) error {
		emit(HostEvent{Acknowledged: true})
		return conflict
	}
	var events []HostEvent
	err := NewHost(fake).Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c1", Text: "hello",
	}, func(event HostEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, conflict) {
		t.Fatalf("err=%v", err)
	}
	if len(events) != 1 || events[0].Item == nil || events[0].Item.ClientMessageID != "c1" ||
		events[0].RetractClientMessageID != "" {
		t.Fatalf("%+v", events)
	}
}

func TestHostPromptDropsBackfillAfterAnswer(t *testing.T) {
	fake := &fakeRuntime{}
	fake.prompt = func(_ context.Context, _ PromptRequest, emit func(HostEvent)) error {
		emit(HostEvent{Acknowledged: true})
		emit(HostEvent{Update: SessionUpdate{Kind: "agent_message_chunk", Text: "Hi", EventID: "a1"}})
		emit(HostEvent{Update: SessionUpdate{Kind: "agent_message_chunk", Text: "Hi", Backfill: true}})
		emit(HostEvent{Terminal: "end_turn"})
		return nil
	}
	var texts []string
	if err := NewHost(fake).Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c1", Text: "hello",
	}, func(event HostEvent) {
		if event.Item != nil && event.Item.Kind == "assistant_message" {
			texts = append(texts, event.Item.Text)
		}
		if event.RetractClientMessageID != "" {
			t.Fatalf("retracted: %+v", event)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if len(texts) != 1 || texts[0] != "Hi" {
		t.Fatalf("%q", texts)
	}
}

func TestHostCancel(t *testing.T) {
	entered := make(chan struct{})
	earlyCancel := make(chan struct{})
	fake := &fakeRuntime{}
	fake.prompt = func(_ context.Context, _ PromptRequest, emit func(HostEvent)) error {
		close(entered)
		<-earlyCancel
		if got := fake.cancelCount(); got != 0 {
			return errors.New("stopped before assistant id")
		}
		emit(HostEvent{AssistantID: "asst-1"})
		if got := fake.cancelCount(); got != 1 || fake.assistant() != "asst-1" {
			return errors.New("stop was not sent once when the assistant id appeared")
		}
		return nil
	}
	host := NewHost(fake)
	done := make(chan error, 1)
	go func() {
		done <- host.Prompt(context.Background(), PromptRequest{
			SessionID: "s", ClientMessageID: "c1", Text: "hello",
		}, func(HostEvent) {})
	}()
	<-entered
	if err := host.Cancel(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}
	close(earlyCancel)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := host.Cancel(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}
	if got := fake.cancelCount(); got != 1 {
		t.Fatalf("cancels=%d", got)
	}
	fake.prompt = func(_ context.Context, _ PromptRequest, emit func(HostEvent)) error {
		emit(HostEvent{AssistantID: "asst-2"})
		return nil
	}
	if err := host.Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c2", Text: "next",
	}, func(HostEvent) {}); err != nil {
		t.Fatal(err)
	}
	if got := fake.cancelCount(); got != 1 {
		t.Fatalf("next turn was stopped: %d", got)
	}
}

func TestHostPromptOfficialRuntimeDisabled(t *testing.T) {
	var events []HostEvent
	err := NewHost(OfficialAcpRuntime{}).Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c1", Text: "hello",
	}, func(event HostEvent) {
		events = append(events, event)
	})
	if err == nil || err.Error() != "official ACP runtime is not enabled" {
		t.Fatalf("err=%v", err)
	}
	if len(events) != 2 || events[1].RetractClientMessageID != "c1" {
		t.Fatalf("%+v", events)
	}
}

func TestHostPromptRejectsOverlap(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	fake := &fakeRuntime{}
	fake.prompt = func(context.Context, PromptRequest, func(HostEvent)) error {
		close(entered)
		<-release
		return nil
	}
	host := NewHost(fake)
	done := make(chan error, 1)
	go func() {
		done <- host.Prompt(context.Background(), PromptRequest{
			SessionID: "s", ClientMessageID: "c1", Text: "first",
		}, func(HostEvent) {})
	}()
	<-entered
	var events []HostEvent
	err := host.Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c2", Text: "second",
	}, func(event HostEvent) {
		events = append(events, event)
	})
	close(release)
	if wait := <-done; wait != nil {
		t.Fatal(wait)
	}
	if !errors.Is(err, ErrTurnBusy) || len(events) != 0 || fake.prompts != 1 {
		t.Fatalf("err=%v events=%+v prompts=%d", err, events, fake.prompts)
	}
}

func TestHostPromptEmitsTerminalOnce(t *testing.T) {
	fake := &fakeRuntime{}
	fake.prompt = func(_ context.Context, _ PromptRequest, emit func(HostEvent)) error {
		emit(HostEvent{Acknowledged: true})
		emit(HostEvent{Terminal: "end_turn"})
		emit(HostEvent{Terminal: "end_turn"})
		emit(HostEvent{Update: SessionUpdate{Kind: "agent_message_chunk", Text: "Next"}})
		emit(HostEvent{Terminal: "end_turn"})
		return nil
	}
	var terminals int
	if err := NewHost(fake).Prompt(context.Background(), PromptRequest{
		SessionID: "s", ClientMessageID: "c1", Text: "hello",
	}, func(event HostEvent) {
		if event.Terminal == "end_turn" {
			terminals++
		}
	}); err != nil {
		t.Fatal(err)
	}
	if terminals != 2 {
		t.Fatalf("terminals=%d", terminals)
	}
}

func TestHostStreamAcknowledged(t *testing.T) {
	if !streamAcknowledged(200, "text/event-stream") || !streamAcknowledged(200, "text/event-stream; charset=utf-8") {
		t.Fatal("200 event-stream is the ack point")
	}
	if streamAcknowledged(200, "application/json") || streamAcknowledged(409, "text/event-stream") || streamAcknowledged(500, "") {
		t.Fatal("only 200 text/event-stream acknowledges")
	}
}

type fakeRuntime struct {
	mu      sync.Mutex
	err     error
	prompt  func(context.Context, PromptRequest, func(HostEvent)) error
	prompts int
	cancels int
	loads   int
	stopped string
}

func (f *fakeRuntime) Prompt(ctx context.Context, req PromptRequest, emit func(HostEvent)) error {
	f.mu.Lock()
	f.prompts++
	fn := f.prompt
	err := f.err
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, req, emit)
	}
	return err
}

func (f *fakeRuntime) Cancel(_ context.Context, _, assistantID string) error {
	f.mu.Lock()
	f.cancels++
	f.stopped = assistantID
	f.mu.Unlock()
	return nil
}

func (f *fakeRuntime) Load(context.Context, string) ([]TimelineItem, error) {
	f.mu.Lock()
	f.loads++
	f.mu.Unlock()
	return nil, nil
}

type pagedFake struct {
	fakeRuntime
	items  []TimelineItem
	cursor string
}

func (p *pagedFake) History(context.Context, string, string) ([]TimelineItem, string, error) {
	return p.items, p.cursor, nil
}

func TestHostLoadReadsPagedHistory(t *testing.T) {
	rt := &pagedFake{
		items:  []TimelineItem{{Kind: "user_message", EventID: "m1", Text: "old"}},
		cursor: "cursor-1",
	}
	items, before, err := NewHost(rt).Load(context.Background(), "session-1", "cursor-0")
	if err != nil || before != "cursor-1" || len(items) != 1 || items[0].Text != "old" || rt.loads != 0 {
		t.Fatalf("items=%#v before=%s loads=%d err=%v", items, before, rt.loads, err)
	}
}

func TestHostLoadFallsBackWhenRuntimeHasNoPages(t *testing.T) {
	rt := &fakeRuntime{}
	items, before, err := NewHost(rt).Load(context.Background(), "session-1", "")
	if err != nil || before != "" || items != nil || rt.loads != 1 {
		t.Fatalf("items=%#v before=%s loads=%d err=%v", items, before, rt.loads, err)
	}
}

func (f *fakeRuntime) cancelCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancels
}

func (f *fakeRuntime) assistant() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}
