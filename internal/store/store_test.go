package store

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestSaveLoadState(t *testing.T) {
	root := testutil.TempRepo(t)
	s := New(root)
	want := state.State{SchemaVersion: "1.0.0", Project: "demo"}
	if err := s.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}
	if err := s.SaveState(want); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	got, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if got.Project != want.Project {
		t.Fatalf("Project = %q, want %q", got.Project, want.Project)
	}
}

func TestAppendEventWritesJSONL(t *testing.T) {
	root := testutil.TempRepo(t)
	s := New(root)
	if err := s.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}
	err := s.AppendEvent(state.Event{ID: "evt-1", Type: "repo.initialized"})
	if err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	events, err := s.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if len(events) != 1 || events[0].Type != "repo.initialized" {
		t.Fatalf("events = %#v", events)
	}
}
