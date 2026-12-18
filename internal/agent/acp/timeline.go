package acp

import "fmt"

// PlanEntry is one row of an ACP plan, rendered as a todo item.
type PlanEntry struct {
	Text   string `json:"text"`
	Status string `json:"status,omitempty"`
}

// SessionUpdate is the normalized ACP update consumed by Reduce.
type SessionUpdate struct {
	Kind         string
	Text         string
	EventID      string
	Replace      bool
	ToolCallID   string
	Title        string
	Status       string
	Input        string
	DisplayType  string
	Data         map[string]any
	Entries      []PlanEntry
	CompactionID string
	Backfill     bool
}

// TimelineItem is one rendered row. Text chunks of the same kind stay on one item
// until the kind or event id changes.
type TimelineItem struct {
	Kind            string
	Text            string
	EventID         string
	ClientMessageID string
	Files           []string
	ToolCallID      string
	Title           string
	Status          string
	Input           string
	DisplayType     string
	Data            map[string]any
	Entries         []PlanEntry
}

// Reducer folds SessionUpdate values into TimelineItem rows.
type Reducer struct {
	items    []TimelineItem
	fallback map[string]string
	seq      int
	settled  string
	turnOpen bool
}

// NewReducer returns an empty reducer.
func NewReducer() *Reducer {
	return &Reducer{fallback: map[string]string{}, turnOpen: true}
}

// Apply appends text onto the current segment, or opens a new one when the kind
// or event id changes. Replace overwrites the segment that already has EventID.
// A chunk with no EventID shares one generated id with the following chunks of
// the same kind. Any other kind, including an empty one, ends that run.
func (r *Reducer) Apply(update SessionUpdate) {
	switch update.Kind {
	case "end_turn", "cancelled", "error":
		if !r.turnOpen {
			return
		}
		r.settled = update.Kind
		r.turnOpen = false
		r.clearFallbacks()
		return
	case "tool_call", "tool_call_update":
		r.turnOpen = true
		r.applyTool(update)
		return
	case "plan":
		r.turnOpen = true
		r.applyPlan(update)
		return
	case "compaction_update":
		r.turnOpen = true
		r.applyCompaction(update)
		return
	case "notification":
		r.turnOpen = true
		r.clearFallbacks()
		r.items = append(r.items, TimelineItem{
			Kind: "notification", Text: update.Text, Status: update.Status, EventID: update.EventID,
		})
		return
	}
	kind := timelineKind(update.Kind)
	if kind == "" {
		return
	}
	r.turnOpen = true
	r.endOtherFallbacks(update.Kind)
	if update.EventID != "" {
		delete(r.fallback, update.Kind)
		if update.Replace {
			for i := range r.items {
				if r.items[i].Kind == kind && r.items[i].EventID == update.EventID {
					r.items[i].Text = update.Text
					return
				}
			}
		} else if n := len(r.items); n > 0 {
			last := &r.items[n-1]
			if last.Kind == kind && last.EventID == update.EventID {
				last.Text += update.Text
				return
			}
		}
		if update.Text == "" && !update.Replace {
			return
		}
		r.items = append(r.items, TimelineItem{Kind: kind, Text: update.Text, EventID: update.EventID})
		return
	}
	if id := r.fallback[update.Kind]; id != "" {
		if update.Text == "" || update.Replace {
			return
		}
		for i := range r.items {
			if r.items[i].EventID == id {
				r.items[i].Text += update.Text
				return
			}
		}
	}
	if update.Text == "" {
		return
	}
	r.seq++
	id := fmt.Sprintf("%s:%d", update.Kind, r.seq)
	r.fallback[update.Kind] = id
	r.items = append(r.items, TimelineItem{Kind: kind, Text: update.Text, EventID: id})
}

// Settled returns the terminal accepted for the current open turn.
// A repeated terminal before any new content is ignored. The next content
// opens another turn, and that turn's terminal replaces this value.
// Terminals never become timeline rows.
func (r *Reducer) Settled() string { return r.settled }

// Items returns a copy of the folded rows in arrival order.
func (r *Reducer) Items() []TimelineItem {
	out := make([]TimelineItem, len(r.items))
	for i, item := range r.items {
		out[i] = item
		if len(item.Entries) > 0 {
			out[i].Entries = append([]PlanEntry(nil), item.Entries...)
		}
		if len(item.Files) > 0 {
			out[i].Files = append([]string(nil), item.Files...)
		}
	}
	return out
}

func (r *Reducer) applyTool(update SessionUpdate) {
	if update.Kind == "tool_call" {
		r.clearFallbacks()
	}
	if update.ToolCallID == "" {
		return
	}
	for i := range r.items {
		if r.items[i].Kind != "tool_call" || r.items[i].ToolCallID != update.ToolCallID {
			continue
		}
		if update.Title != "" {
			r.items[i].Title = update.Title
		}
		if update.Status != "" {
			r.items[i].Status = update.Status
		}
		if update.Text != "" {
			r.items[i].Text = update.Text
		}
		if update.Input != "" {
			r.items[i].Input = update.Input
		}
		if update.DisplayType != "" {
			r.items[i].DisplayType = update.DisplayType
			r.items[i].Data = update.Data
		}
		return
	}
	r.items = append(r.items, TimelineItem{
		Kind:        "tool_call",
		EventID:     update.ToolCallID,
		ToolCallID:  update.ToolCallID,
		Title:       update.Title,
		Status:      update.Status,
		Text:        update.Text,
		Input:       update.Input,
		DisplayType: update.DisplayType,
		Data:        update.Data,
	})
}

func (r *Reducer) applyPlan(update SessionUpdate) {
	r.clearFallbacks()
	entries := append([]PlanEntry(nil), update.Entries...)
	for i := range r.items {
		if r.items[i].Kind == "todo" && r.items[i].EventID == "acp-plan" {
			r.items[i].Entries = entries
			return
		}
	}
	r.items = append(r.items, TimelineItem{Kind: "todo", EventID: "acp-plan", Entries: entries})
}

func (r *Reducer) applyCompaction(update SessionUpdate) {
	r.clearFallbacks()
	id := update.CompactionID
	if id == "" {
		id = "compaction"
	}
	for i := range r.items {
		if r.items[i].Kind == "compaction" && r.items[i].EventID == id {
			if update.Status != "" {
				r.items[i].Status = update.Status
			}
			if update.Text != "" {
				r.items[i].Text = update.Text
			}
			return
		}
	}
	r.items = append(r.items, TimelineItem{Kind: "compaction", EventID: id, Status: update.Status, Text: update.Text})
}

func (r *Reducer) clearFallbacks() {
	clear(r.fallback)
}

func (r *Reducer) endOtherFallbacks(kind string) {
	for existing := range r.fallback {
		if existing != kind {
			delete(r.fallback, existing)
		}
	}
}

func timelineKind(updateKind string) string {
	switch updateKind {
	case "agent_message_chunk":
		return "assistant_message"
	case "agent_thought_chunk":
		return "reasoning"
	default:
		return ""
	}
}
