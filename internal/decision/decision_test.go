package decision

import (
	"os"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRecordDecisionPersistsStateAndEvent(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Record(root, Input{ID: "d1", Summary: "Use repo-local state"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Decisions) != 1 {
		t.Fatalf("decisions length = %d, want 1", len(st.Decisions))
	}
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	recorded := eventsOfType(events, "decision.recorded")
	if len(recorded) != 1 {
		t.Fatalf("decision.recorded events length = %d, want 1", len(recorded))
	}
	evt := recorded[0]
	if evt.ID != "evt-d1" {
		t.Fatalf("event ID = %q, want %q", evt.ID, "evt-d1")
	}
	if evt.Actor != "workctl" {
		t.Fatalf("event Actor = %q, want %q", evt.Actor, "workctl")
	}
	if evt.Payload["decision_id"] != "d1" {
		t.Fatalf("event decision_id = %v, want %q", evt.Payload["decision_id"], "d1")
	}
	if evt.Payload["summary"] != "Use repo-local state" {
		t.Fatalf("event summary = %v, want %q", evt.Payload["summary"], "Use repo-local state")
	}
}

func TestRecordAppendsEventBeforeStateSaveFails(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	if err := os.Mkdir(s.StatePath()+".tmp", 0755); err != nil {
		t.Fatalf("create state temp dir: %v", err)
	}

	err := Record(root, Input{ID: "d1", Summary: "Use repo-local state"})

	if err == nil {
		t.Fatal("Record() error = nil, want error")
	}
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Decisions) != 0 {
		t.Fatalf("decisions length = %d, want 0", len(st.Decisions))
	}
	events, err := s.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	recorded := eventsOfType(events, "decision.recorded")
	if len(recorded) != 1 {
		t.Fatalf("decision.recorded events length = %d, want 1", len(recorded))
	}
}

func eventsOfType(events []state.Event, typ string) []state.Event {
	var matched []state.Event
	for _, evt := range events {
		if evt.Type == typ {
			matched = append(matched, evt)
		}
	}
	return matched
}
