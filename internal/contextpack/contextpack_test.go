package contextpack

import (
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestBuildWorkerContextPackIncludesWorkContractsAndCommands(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work = []state.WorkItem{
		{
			ID:        "W001",
			Kind:      state.WorkImplementation,
			Role:      state.RoleWorker,
			Status:    state.WorkReady,
			Title:     "Implement worker API",
			Consumes:  []string{"api:v1"},
			Publishes: []string{"worker:result"},
		},
		{
			ID:        "W002",
			Kind:      state.WorkIntegration,
			Role:      state.RoleWorker,
			Status:    state.WorkReady,
			Title:     "Unrelated consumer",
			Consumes:  []string{"worker:result"},
			Publishes: []string{"other:result"},
		},
	}
	st.Contracts = []state.Contract{
		{ID: "api:v1", Provider: "W000", Consumers: []string{"W001"}, Summary: "Input API"},
		{ID: "worker:result", Provider: "W001", Consumers: []string{"W002"}, Summary: "Worker result"},
		{ID: "other:result", Provider: "W002", Summary: "Other result"},
	}
	st.Decisions = []state.Decision{
		{ID: "d1", Summary: "Use repo-local state"},
	}
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	if err := s.AppendEvent(state.Event{ID: "evt-work", Type: "work.claimed", WorkID: "W001"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	if err := s.AppendEvent(state.Event{ID: "evt-other", Type: "work.claimed", WorkID: "W002"}); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}

	pack, err := Build(root, state.RoleWorker, "W001")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if pack.Work == nil || pack.Work.ID != "W001" {
		t.Fatalf("Pack.Work = %+v, want W001", pack.Work)
	}
	if len(pack.Contracts) != 2 {
		t.Fatalf("Contracts length = %d, want 2: %+v", len(pack.Contracts), pack.Contracts)
	}
	if !hasContract(pack.Contracts, "api:v1") || !hasContract(pack.Contracts, "worker:result") {
		t.Fatalf("Contracts missing relevant ids: %+v", pack.Contracts)
	}
	if len(pack.Decisions) != 1 || pack.Decisions[0].ID != "d1" {
		t.Fatalf("Decisions = %+v, want d1", pack.Decisions)
	}
	if len(pack.Events) != 1 || pack.Events[0].ID != "evt-work" {
		t.Fatalf("Events = %+v, want only W001 event", pack.Events)
	}
	for _, command := range []string{"claim", "context", "event", "question", "gate", "submit"} {
		if !strings.Contains(pack.Prompt, command) {
			t.Fatalf("worker prompt missing %q: %q", command, pack.Prompt)
		}
	}
	if !strings.Contains(pack.Prompt, "workctl") {
		t.Fatalf("worker prompt missing workctl: %q", pack.Prompt)
	}
}

func TestBuildCoordinatorPromptIncludesHumanQuestionRule(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	pack, err := Build(root, state.RoleCoordinator, "")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if !strings.Contains(pack.Prompt, "only role") || !strings.Contains(pack.Prompt, "talks to humans") {
		t.Fatalf("coordinator prompt missing human question rule: %q", pack.Prompt)
	}
}

func TestBuildWorkerRequiresWork(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	_, err := Build(root, state.RoleWorker, "")
	if err == nil {
		t.Fatal("Build() error = nil, want error")
	}
}

func TestBuildRejectsUnknownRole(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	_, err := Build(root, state.Role("badger"), "")
	if err == nil {
		t.Fatal("Build() error = nil, want error")
	}
}

func hasContract(contracts []state.Contract, id string) bool {
	for _, contract := range contracts {
		if contract.ID == id {
			return true
		}
	}
	return false
}
