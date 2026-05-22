package work

import (
	"os"
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestCreateWorkItemPersistsPendingWork(t *testing.T) {
	root := initializedRepo(t)

	err := Create(root, state.WorkItem{
		ID:     "W001",
		Kind:   state.WorkImplementation,
		Role:   state.RoleWorker,
		Status: state.WorkPending,
		Title:  "Implement work items",
	})

	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Work) != 1 {
		t.Fatalf("Work length = %d, want 1", len(st.Work))
	}
	item := st.Work[0]
	if item.ID != "W001" || item.Status != state.WorkPending || item.Kind != state.WorkImplementation || item.Role != state.RoleWorker {
		t.Fatalf("stored work item = %+v", item)
	}
	if item.CreatedAt == "" || item.UpdatedAt == "" {
		t.Fatalf("expected timestamps to be set, got CreatedAt=%q UpdatedAt=%q", item.CreatedAt, item.UpdatedAt)
	}
}

func TestCreateRejectsTerminalStatus(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkDone, state.WorkFailed, state.WorkAbandoned} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)

			err := Create(root, state.WorkItem{
				ID:     "W001",
				Kind:   state.WorkImplementation,
				Role:   state.RoleWorker,
				Status: status,
				Title:  "Terminal at creation",
			})

			if err == nil {
				t.Fatal("Create() error = nil, want terminal status error")
			}
		})
	}
}

func TestUpdateWorkItemReplacesPlannerFields(t *testing.T) {
	root := initializedRepo(t)
	if err := Create(root, state.WorkItem{
		ID:              "W001",
		Kind:            state.WorkImplementation,
		Role:            state.RoleWorker,
		Status:          state.WorkPending,
		Title:           "Implement initial work",
		DependsOn:       []string{"OLD"},
		ContextFiles:    []string{"old.md"},
		AllowedWriteSet: []string{"old.go"},
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writeState(t, root, func(st *state.State) {
		st.Work = append(st.Work,
			state.WorkItem{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Done dependency"},
			state.WorkItem{ID: "W099", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Done dependency"},
		)
	})

	err := Update(root, "W001", UpdateInput{
		Title:           stringPtr("Implement updated work"),
		Kind:            stringPtr(string(state.WorkIntegration)),
		Role:            stringPtr(string(state.RoleReviewer)),
		DependsOn:       listPtr([]string{"W000", "W099"}),
		ContextFiles:    listPtr([]string{"docs/spec.md"}),
		AllowedWriteSet: listPtr([]string{"internal/work/work.go"}),
		Gates:           listPtr([]string{"go test ./internal/work"}),
		Consumes:        listPtr([]string{"api:v1"}),
		Publishes:       listPtr([]string{"api:v2"}),
		ClaimTTLSeconds: intPtr(120),
	})

	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkReady))}); err != nil {
		t.Fatalf("Update() ready error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkReady || item.Title != "Implement updated work" || item.Kind != state.WorkIntegration || item.Role != state.RoleReviewer {
		t.Fatalf("updated scalar fields = %+v", item)
	}
	if strings.Join(item.DependsOn, ",") != "W000,W099" {
		t.Fatalf("DependsOn = %#v, want W000,W099", item.DependsOn)
	}
	if strings.Join(item.ContextFiles, ",") != "docs/spec.md" {
		t.Fatalf("ContextFiles = %#v, want docs/spec.md", item.ContextFiles)
	}
	if strings.Join(item.AllowedWriteSet, ",") != "internal/work/work.go" {
		t.Fatalf("AllowedWriteSet = %#v, want internal/work/work.go", item.AllowedWriteSet)
	}
	if strings.Join(item.Gates, ",") != "go test ./internal/work" || strings.Join(item.Consumes, ",") != "api:v1" || strings.Join(item.Publishes, ",") != "api:v2" {
		t.Fatalf("updated contract fields = gates=%#v consumes=%#v publishes=%#v", item.Gates, item.Consumes, item.Publishes)
	}
	if item.ClaimTTLSeconds != 120 {
		t.Fatalf("ClaimTTLSeconds = %d, want 120", item.ClaimTTLSeconds)
	}
}

func TestUpdateRejectsIllegalStatusTransition(t *testing.T) {
	root := initializedRepo(t)
	if err := Create(root, state.WorkItem{
		ID:     "W001",
		Kind:   state.WorkImplementation,
		Role:   state.RoleWorker,
		Status: state.WorkReady,
		Title:  "Ready work",
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkDone))})

	if err == nil {
		t.Fatal("Update() error = nil, want illegal transition error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if item := findWork(t, st, "W001"); item.Status != state.WorkReady {
		t.Fatalf("status = %q, want unchanged ready", item.Status)
	}
}

func TestUpdateRejectsTerminalReopen(t *testing.T) {
	for _, from := range []state.WorkStatus{state.WorkDone, state.WorkFailed, state.WorkAbandoned} {
		t.Run(string(from), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: from, Title: "Terminal work"},
				}
			})

			err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkReady))})

			if err == nil {
				t.Fatal("Update() error = nil, want terminal reopen error")
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if item := findWork(t, st, "W001"); item.Status != from {
				t.Fatalf("status = %q, want unchanged %q", item.Status, from)
			}
		})
	}
}

func TestUpdateRejectsSemanticExecutableTransitions(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkClaimed, state.WorkNeedsReview, state.WorkDone} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Ready work"},
				}
			})

			err := Update(root, "W001", UpdateInput{Status: stringPtr(string(status))})

			if err == nil {
				t.Fatal("Update() error = nil, want semantic transition error")
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if item := findWork(t, st, "W001"); item.Status != state.WorkReady {
				t.Fatalf("status = %q, want unchanged ready", item.Status)
			}
		})
	}
}

func TestUpdateRejectsResolvedQuestionBlockerToImplementing(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "answered", Answer: "yes", Options: []string{"yes"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
		}
	})

	err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkImplementing))})

	if err == nil {
		t.Fatal("Update() error = nil, want semantic active transition error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkBlockedOnQuestion {
		t.Fatalf("status = %q, want unchanged blocked_on_question", item.Status)
	}
	if strings.Join(item.BlockedBy, ",") != "question:q-1" {
		t.Fatalf("BlockedBy = %#v, want original question blocker", item.BlockedBy)
	}
}

func TestUpdateRejectsResolvedApprovalBlockerToImplementing(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "a-1", Type: "plan_approval", Status: "answered", Answer: "approve"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Blocked", BlockedBy: []string{"approval:a-1"}},
		}
	})

	err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkImplementing))})

	if err == nil {
		t.Fatal("Update() error = nil, want semantic active transition error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkBlockedOnApproval {
		t.Fatalf("status = %q, want unchanged blocked_on_approval", item.Status)
	}
	if strings.Join(item.BlockedBy, ",") != "approval:a-1" {
		t.Fatalf("BlockedBy = %#v, want original approval blocker", item.BlockedBy)
	}
}

func TestUpdateRejectsGenericActiveStatuses(t *testing.T) {
	tests := []struct {
		status state.WorkStatus
		from   state.WorkStatus
	}{
		{status: state.WorkPlanning, from: state.WorkClaimed},
		{status: state.WorkVerifying, from: state.WorkImplementing},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: tt.from, Title: "Active work", ClaimedBy: "agent-1", ClaimedAt: "2026-05-22T00:00:00Z"},
				}
			})

			err := Update(root, "W001", UpdateInput{Status: stringPtr(string(tt.status))})

			if err == nil {
				t.Fatal("Update() error = nil, want semantic active transition error")
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if item := findWork(t, st, "W001"); item.Status != tt.from {
				t.Fatalf("status = %q, want unchanged %q", item.Status, tt.from)
			}
		})
	}
}

func TestUpdateRejectsSemanticStatusNoops(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkClaimed, state.WorkImplementing} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Semantic work", ClaimedBy: "agent-1", ClaimedAt: "2026-05-22T00:00:00Z"},
				}
			})

			err := Update(root, "W001", UpdateInput{Status: stringPtr(string(status))})

			if err == nil {
				t.Fatal("Update() error = nil, want semantic no-op rejection")
			}
			if !strings.Contains(err.Error(), "semantic lifecycle command") {
				t.Fatalf("Update() error = %q, want semantic lifecycle guidance", err.Error())
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if item := findWork(t, st, "W001"); item.Status != status {
				t.Fatalf("status = %q, want unchanged %q", item.Status, status)
			}
		})
	}
}

func TestUpdateRejectsExecutableStatusWithIncompleteDependencies(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Dependent", DependsOn: []string{"W000"}},
		}
	})

	err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkReady))})

	if err == nil {
		t.Fatal("Update() error = nil, want incomplete dependency error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if item := findWork(t, st, "W001"); item.Status != state.WorkPending {
		t.Fatalf("status = %q, want unchanged pending", item.Status)
	}
}

func TestUpdateRejectsExecutableStatusWithUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
		}
	})

	err := Update(root, "W001", UpdateInput{Status: stringPtr(string(state.WorkImplementing))})

	if err == nil {
		t.Fatal("Update() error = nil, want unresolved blocker error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if item := findWork(t, st, "W001"); item.Status != state.WorkBlockedOnQuestion {
		t.Fatalf("status = %q, want unchanged blocked_on_question", item.Status)
	}
}

func TestUpdateRejectsClearingUnresolvedBlockersWhileActivatingWork(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
		}
	})

	err := Update(root, "W001", UpdateInput{
		Status:    stringPtr(string(state.WorkImplementing)),
		BlockedBy: listPtr([]string{}),
	})

	if err == nil {
		t.Fatal("Update() error = nil, want unresolved blocker preservation error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkBlockedOnQuestion {
		t.Fatalf("status = %q, want unchanged blocked_on_question", item.Status)
	}
	if strings.Join(item.BlockedBy, ",") != "question:q-1" {
		t.Fatalf("BlockedBy = %#v, want original question blocker", item.BlockedBy)
	}
}

func TestUpdateRejectsClearingGatesAfterSubmit(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{
				ID:       "W001",
				Kind:     state.WorkImplementation,
				Role:     state.RoleWorker,
				Status:   state.WorkNeedsReview,
				Title:    "Submitted",
				Gates:    []string{"go test ./internal/work"},
				Evidence: []state.Evidence{{Type: "note", Summary: "Submitted"}},
			},
		}
	})

	err := Update(root, "W001", UpdateInput{Gates: listPtr([]string{})})

	if err == nil {
		t.Fatal("Update() error = nil, want active gate edit error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if strings.Join(item.Gates, ",") != "go test ./internal/work" {
		t.Fatalf("Gates = %#v, want original required gate", item.Gates)
	}
}

func TestNextReturnsReadyWorkForRole(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Ready worker"},
			{ID: "W002", Kind: state.WorkResearch, Role: state.RoleScout, Status: state.WorkReady, Title: "Ready scout"},
			{ID: "W003", Kind: state.WorkReview, Role: state.RoleWorker, Status: state.WorkPending, Title: "Pending worker"},
		}
	})

	items, err := Next(root, state.RoleWorker)

	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("Next() returned %d items, want 1: %+v", len(items), items)
	}
	if items[0].ID != "W001" {
		t.Fatalf("Next()[0].ID = %q, want W001", items[0].ID)
	}
}

func TestNextSkipsReadyWorkWithIncompleteDependencies(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RolePlanner, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependent", DependsOn: []string{"W000"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Independent"},
		}
	})

	items, err := Next(root, state.RoleWorker)

	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != "W002" {
		t.Fatalf("Next() returned %+v, want only W002", items)
	}
}

func TestNextSkipsReadyWorkWithUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Approvals = []state.Approval{
			{ID: "a-1", Type: "plan_approval", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Question blocked", BlockedBy: []string{"question:q-1"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Approval blocked", BlockedBy: []string{"approval:a-1"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Available"},
		}
	})

	items, err := Next(root, state.RoleWorker)

	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != "W003" {
		t.Fatalf("Next() returned %+v, want only W003", items)
	}
}

func TestNextSkipsReadyWorkWithUnsafeTargetFiles(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Unsafe", TargetFiles: []string{"../outside"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Safe", TargetFiles: []string{"internal/work/work.go"}},
		}
	})

	items, err := Next(root, state.RoleWorker)

	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != "W002" {
		t.Fatalf("Next() returned %+v, want only W002", items)
	}
}

func TestClaimOnlyClaimsReadyWork(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Ready worker"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Pending worker"},
		}
	})

	if err := Claim(root, "W001", "codex-worker-1"); err != nil {
		t.Fatalf("Claim() ready error = %v", err)
	}
	if err := Claim(root, "W002", "codex-worker-2"); err == nil {
		t.Fatal("Claim() pending error = nil, want error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	claimed := findWork(t, st, "W001")
	if claimed.Status != state.WorkClaimed {
		t.Fatalf("claimed status = %q, want %q", claimed.Status, state.WorkClaimed)
	}
	if claimed.ClaimedBy != "codex-worker-1" || claimed.ClaimedAt == "" {
		t.Fatalf("claim fields not set: %+v", claimed)
	}
	pending := findWork(t, st, "W002")
	if pending.Status != state.WorkPending || pending.ClaimedBy != "" {
		t.Fatalf("pending item changed unexpectedly: %+v", pending)
	}
}

func TestClaimRejectsReadyWorkWithUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Approvals = []state.Approval{
			{ID: "a-1", Type: "plan_approval", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Question blocked", BlockedBy: []string{"question:q-1"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Approval blocked", BlockedBy: []string{"approval:a-1"}},
		}
	})

	if err := Claim(root, "W001", "codex-worker-1"); err == nil {
		t.Fatal("Claim() question-blocked error = nil, want error")
	}
	if err := Claim(root, "W002", "codex-worker-2"); err == nil {
		t.Fatal("Claim() approval-blocked error = nil, want error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	for _, id := range []string{"W001", "W002"} {
		item := findWork(t, st, id)
		if item.Status != state.WorkReady || item.ClaimedBy != "" {
			t.Fatalf("blocked item %s changed unexpectedly: %+v", id, item)
		}
	}
}

func TestClaimRejectsReadyWorkWithIncompleteDependencies(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependent", DependsOn: []string{"W000"}},
		}
	})

	err := Claim(root, "W001", "codex-worker-1")

	if err == nil {
		t.Fatal("Claim() error = nil, want incomplete dependency error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkReady || item.ClaimedBy != "" {
		t.Fatalf("dependent item changed unexpectedly: %+v", item)
	}
}

func TestUpdateRejectsLifecycleCriticalEditsOnReadyWork(t *testing.T) {
	tests := []struct {
		name        string
		mutateState func(*state.State)
		input       UpdateInput
		wantField   string
		assertItem  func(*testing.T, state.WorkItem)
	}{
		{
			name: "depends_on",
			mutateState: func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Incomplete dependency"},
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependent", DependsOn: []string{"W000"}},
				}
			},
			input:     UpdateInput{DependsOn: listPtr([]string{})},
			wantField: "depends_on",
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				if strings.Join(item.DependsOn, ",") != "W000" {
					t.Fatalf("DependsOn = %#v, want W000", item.DependsOn)
				}
			},
		},
		{
			name: "blocked_by",
			mutateState: func(st *state.State) {
				st.Questions = []state.Question{
					{ID: "q-1", WorkID: "W001", Status: "pending"},
				}
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
				}
			},
			input:     UpdateInput{BlockedBy: listPtr([]string{})},
			wantField: "blocked_by",
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				if strings.Join(item.BlockedBy, ",") != "question:q-1" {
					t.Fatalf("BlockedBy = %#v, want question:q-1", item.BlockedBy)
				}
			},
		},
		{
			name: "gates",
			mutateState: func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Gated", Gates: []string{"go test ./internal/work"}},
				}
			},
			input:     UpdateInput{Gates: listPtr([]string{})},
			wantField: "gates",
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				if strings.Join(item.Gates, ",") != "go test ./internal/work" {
					t.Fatalf("Gates = %#v, want go test ./internal/work", item.Gates)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, tt.mutateState)

			err := Update(root, "W001", tt.input)

			if err == nil {
				t.Fatalf("Update() error = nil, want %s edit rejection", tt.wantField)
			}
			if !strings.Contains(err.Error(), tt.wantField) {
				t.Fatalf("Update() error = %q, want %s", err.Error(), tt.wantField)
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			item := findWork(t, st, "W001")
			if item.Status != state.WorkReady || item.ClaimedBy != "" {
				t.Fatalf("ready item changed unexpectedly: %+v", item)
			}
			tt.assertItem(t, item)
		})
	}
}

func TestClaimDoesNotSaveStateWhenEventAppendFails(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Ready worker"},
		}
	})
	s := store.New(root)
	if err := os.Remove(s.EventsPath()); err != nil {
		t.Fatalf("Remove(events) error = %v", err)
	}
	if err := os.Mkdir(s.EventsPath(), 0755); err != nil {
		t.Fatalf("Mkdir(events path) error = %v", err)
	}

	err := Claim(root, "W001", "codex-worker-1")

	if err == nil {
		t.Fatal("Claim() error = nil, want event append error")
	}
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkReady {
		t.Fatalf("status = %q, want unchanged %q", item.Status, state.WorkReady)
	}
	if item.ClaimedBy != "" || item.ClaimedAt != "" {
		t.Fatalf("claim fields changed unexpectedly: %+v", item)
	}
}

func TestSubmitMovesWorkToNeedsReview(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkClaimed, Title: "Claimed worker"},
		}
	})

	err := Submit(root, "W001", state.Evidence{
		Type:    "note",
		Summary: "Implemented work package",
	})

	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkNeedsReview {
		t.Fatalf("status = %q, want %q", item.Status, state.WorkNeedsReview)
	}
	if len(item.Evidence) != 1 {
		t.Fatalf("Evidence length = %d, want 1", len(item.Evidence))
	}
	if item.Evidence[0].Type != "note" || item.Evidence[0].Summary != "Implemented work package" || item.Evidence[0].CreatedAt == "" {
		t.Fatalf("stored evidence = %+v", item.Evidence[0])
	}
}

func TestSubmitRejectsActiveWorkWithIncompleteDependencies(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkClaimed, Title: "Dependent", DependsOn: []string{"W000"}},
		}
	})

	err := Submit(root, "W001", state.Evidence{Type: "note", Summary: "Bypassed dependency"})

	if err == nil {
		t.Fatal("Submit() error = nil, want incomplete dependency error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkClaimed || len(item.Evidence) != 0 {
		t.Fatalf("dependent work changed unexpectedly: %+v", item)
	}
}

func TestSubmitRejectsActiveWorkWithUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkImplementing, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
		}
	})

	err := Submit(root, "W001", state.Evidence{Type: "note", Summary: "Bypassed blocker"})

	if err == nil {
		t.Fatal("Submit() error = nil, want unresolved blocker error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := findWork(t, st, "W001")
	if item.Status != state.WorkImplementing || len(item.Evidence) != 0 {
		t.Fatalf("blocked work changed unexpectedly: %+v", item)
	}
}

func TestSubmitOnlyAcceptsActiveWork(t *testing.T) {
	allowed := []state.WorkStatus{
		state.WorkClaimed,
		state.WorkImplementing,
		state.WorkVerifying,
	}
	for _, status := range allowed {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Active worker"},
				}
			})

			err := Submit(root, "W001", state.Evidence{
				Type:    "note",
				Summary: "Implemented work package",
			})

			if err != nil {
				t.Fatalf("Submit() error = %v", err)
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			item := findWork(t, st, "W001")
			if item.Status != state.WorkNeedsReview {
				t.Fatalf("status = %q, want %q", item.Status, state.WorkNeedsReview)
			}
			if len(item.Evidence) != 1 {
				t.Fatalf("Evidence length = %d, want 1", len(item.Evidence))
			}
		})
	}

	rejected := []state.WorkStatus{
		state.WorkPending,
		state.WorkReady,
		state.WorkNeedsReview,
		state.WorkDone,
		state.WorkFailed,
		state.WorkAbandoned,
	}
	for _, status := range rejected {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Inactive worker"},
				}
			})

			err := Submit(root, "W001", state.Evidence{
				Type:    "note",
				Summary: "Implemented work package",
			})

			if err == nil {
				t.Fatal("Submit() error = nil, want status error")
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			item := findWork(t, st, "W001")
			if item.Status != status {
				t.Fatalf("status = %q, want unchanged %q", item.Status, status)
			}
			if len(item.Evidence) != 0 {
				t.Fatalf("Evidence length = %d, want 0", len(item.Evidence))
			}
		})
	}
}

func TestCompleteRequiresPassingGates(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "Needs gates", Gates: []string{"go test ./..."}, Evidence: []state.Evidence{{Type: "test", Summary: "Ran tests"}}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "Waived gates", Gates: []string{"go test ./..."}, Evidence: []state.Evidence{{Type: "approval-waiver", Summary: "Coordinator waived gates"}}},
		}
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W001", Command: "go test ./...", Status: "failed", ExitCode: 1},
		}
	})

	if err := Complete(root, "W001"); err == nil {
		t.Fatal("Complete() error = nil, want missing passing gate error")
	}
	writeState(t, root, func(st *state.State) {
		st.Gates = append(st.Gates, state.GateRun{ID: "gate-2", WorkID: "W001", Command: "go test ./...", Status: "passed", ExitCode: 0})
	})
	if err := Complete(root, "W001"); err != nil {
		t.Fatalf("Complete() with passing gate error = %v", err)
	}
	if err := Complete(root, "W002"); err == nil {
		t.Fatal("Complete() with approval waiver error = nil, want missing passing gate error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if findWork(t, st, "W001").Status != state.WorkDone {
		t.Fatalf("W001 status = %q, want done", findWork(t, st, "W001").Status)
	}
	if findWork(t, st, "W002").Status != state.WorkNeedsReview {
		t.Fatalf("W002 status = %q, want needs_review", findWork(t, st, "W002").Status)
	}
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !hasEvent(events, "work.completed", "W001") {
		t.Fatal("expected work.completed event for W001")
	}
}

func TestCompleteRequiresEvidence(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "No gates"},
		}
	})

	if err := Complete(root, "W001"); err == nil {
		t.Fatal("Complete() error = nil, want missing evidence error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if findWork(t, st, "W001").Status != state.WorkNeedsReview {
		t.Fatalf("W001 status = %q, want needs_review", findWork(t, st, "W001").Status)
	}
}

func TestCompleteRejectsIncompleteDependenciesAndUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W002", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "Dependent", DependsOn: []string{"W000"}, Evidence: []state.Evidence{{Type: "note", Summary: "Evidence"}}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "Blocked", BlockedBy: []string{"question:q-1"}, Evidence: []state.Evidence{{Type: "note", Summary: "Evidence"}}},
		}
	})

	if err := Complete(root, "W001"); err == nil {
		t.Fatal("Complete() dependency error = nil, want error")
	}
	if err := Complete(root, "W002"); err == nil {
		t.Fatal("Complete() blocker error = nil, want error")
	}
}

func TestCompleteRequiresLatestRequiredGatePassing(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "Needs latest gate", Gates: []string{"go test ./..."}, Evidence: []state.Evidence{{Type: "test", Summary: "Ran tests"}}},
		}
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W001", Command: "go test ./...", Status: "passed", ExitCode: 0, FinishedAt: "2026-05-22T01:00:00Z"},
			{ID: "gate-2", WorkID: "W001", Command: "go test ./...", Status: "failed", ExitCode: 1, FinishedAt: "2026-05-22T02:00:00Z"},
		}
	})

	err := Complete(root, "W001")

	if err == nil {
		t.Fatal("Complete() error = nil, want latest failed gate error")
	}
}

func TestCreateAndUpdateRejectUnsafePathFields(t *testing.T) {
	root := initializedRepo(t)

	if err := Create(root, state.WorkItem{
		ID:           "W001",
		Kind:         state.WorkImplementation,
		Role:         state.RoleWorker,
		Status:       state.WorkPending,
		Title:        "Unsafe context",
		ContextFiles: []string{"../context.md"},
	}); err == nil {
		t.Fatal("Create() context path error = nil, want unsafe path error")
	}

	if err := Create(root, state.WorkItem{
		ID:     "W002",
		Kind:   state.WorkImplementation,
		Role:   state.RoleWorker,
		Status: state.WorkPending,
		Title:  "Safe work",
	}); err != nil {
		t.Fatalf("Create() safe error = %v", err)
	}
	if err := Update(root, "W002", UpdateInput{AllowedWriteSet: listPtr([]string{"/tmp/outside.go"})}); err == nil {
		t.Fatal("Update() allowed-write path error = nil, want unsafe path error")
	}
	if err := Submit(root, "W002", state.Evidence{Type: "test", Path: "../evidence.log"}); err == nil {
		t.Fatal("Submit() evidence path error = nil, want unsafe path error")
	}
}

func TestCompleteAllowsSubmittedWorkWithNoRequiredGates(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkNeedsReview, Title: "No gates", Evidence: []state.Evidence{{Type: "note", Summary: "Implementation evidence"}}},
		}
	})

	if err := Complete(root, "W001"); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if findWork(t, st, "W001").Status != state.WorkDone {
		t.Fatalf("W001 status = %q, want done", findWork(t, st, "W001").Status)
	}
}

func initializedRepo(t *testing.T) string {
	t.Helper()
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	return root
}

func writeState(t *testing.T, root string, mutate func(*state.State)) {
	t.Helper()
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	mutate(&st)
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
}

func findWork(t *testing.T, st state.State, id string) state.WorkItem {
	t.Helper()
	for _, item := range st.Work {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("work item %q not found", id)
	return state.WorkItem{}
}

func hasEvent(events []state.Event, eventType string, workID string) bool {
	for _, evt := range events {
		if evt.Type == eventType && (workID == "" || strings.EqualFold(evt.WorkID, workID)) {
			return true
		}
	}
	return false
}

func stringPtr(value string) *string {
	return &value
}

func listPtr(value []string) *[]string {
	return &value
}

func intPtr(value int) *int {
	return &value
}
