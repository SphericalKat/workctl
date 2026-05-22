package reconcile

import (
	"testing"
	"time"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestReconcileMarksDependencyFreePendingWorkReady(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Ready work"},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 1 {
		t.Fatalf("summary.Ready = %d, want 1", summary.Ready)
	}
	item := loadWork(t, root, "W001")
	if item.Status != state.WorkReady {
		t.Fatalf("status = %q, want %q", item.Status, state.WorkReady)
	}
	if !hasEvent(t, root, "reconcile.completed") {
		t.Fatal("expected reconcile.completed event")
	}
}

func TestReconcileLeavesDependentWorkPendingUntilDepsDone(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Dependent", DependsOn: []string{"W001"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Blocked", BlockedBy: []string{"question:Q001"}},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 0 {
		t.Fatalf("summary.Ready = %d, want 0", summary.Ready)
	}
	if item := loadWork(t, root, "W002"); item.Status != state.WorkPending {
		t.Fatalf("dependent status = %q, want %q", item.Status, state.WorkPending)
	}
	if item := loadWork(t, root, "W003"); item.Status != state.WorkPending {
		t.Fatalf("blocked status = %q, want %q", item.Status, state.WorkPending)
	}
}

func TestReconcileDemotesReadyWorkWithIncompleteDependencies(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependent", DependsOn: []string{"W001"}},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 0 {
		t.Fatalf("summary.Ready = %d, want 0", summary.Ready)
	}
	if item := loadWork(t, root, "W002"); item.Status != state.WorkPending {
		t.Fatalf("dependent status = %q, want %q", item.Status, state.WorkPending)
	}
}

func TestReconcileDemotesReadyWorkWithUnresolvedBlockers(t *testing.T) {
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

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 0 {
		t.Fatalf("summary.Ready = %d, want 0", summary.Ready)
	}
	if item := loadWork(t, root, "W001"); item.Status != state.WorkBlockedOnQuestion {
		t.Fatalf("question-blocked status = %q, want %q", item.Status, state.WorkBlockedOnQuestion)
	}
	if item := loadWork(t, root, "W002"); item.Status != state.WorkBlockedOnApproval {
		t.Fatalf("approval-blocked status = %q, want %q", item.Status, state.WorkBlockedOnApproval)
	}
}

func TestReconcileDoesNotPromoteBlockedWorkWithEmptyBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "unrelated", Type: "plan_approval", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Blocked without explicit blocker"},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 0 {
		t.Fatalf("summary.Ready = %d, want 0", summary.Ready)
	}
	if item := loadWork(t, root, "W001"); item.Status == state.WorkReady {
		t.Fatalf("status = %q, want not ready", item.Status)
	}
}

func TestReconcileUnblocksAnsweredQuestionsWhenDepsDone(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W002", Status: "answered", Answer: "Use repo-local state"},
			{ID: "q-2", WorkID: "W002", Status: "answered", Answer: "Keep the current scope"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Dependency"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked", DependsOn: []string{"W001"}, BlockedBy: []string{"q-1", "question:q-2"}},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 1 {
		t.Fatalf("summary.Ready = %d, want 1", summary.Ready)
	}
	item := loadWork(t, root, "W002")
	if item.Status != state.WorkReady {
		t.Fatalf("status = %q, want %q", item.Status, state.WorkReady)
	}
	if len(item.BlockedBy) != 0 {
		t.Fatalf("BlockedBy = %+v, want empty", item.BlockedBy)
	}
}

func TestReconcileUnblocksAnsweredApprovalsWhenDepsDone(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "plan_approval", Status: "answered", Answer: "approve"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Dependency"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Blocked", DependsOn: []string{"W001"}, BlockedBy: []string{"approval:approval-1"}},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Ready != 1 {
		t.Fatalf("summary.Ready = %d, want 1", summary.Ready)
	}
	item := loadWork(t, root, "W002")
	if item.Status != state.WorkReady {
		t.Fatalf("status = %q, want %q", item.Status, state.WorkReady)
	}
	if len(item.BlockedBy) != 0 {
		t.Fatalf("BlockedBy = %+v, want empty", item.BlockedBy)
	}
}

func TestReconcileSweepsExpiredClaims(t *testing.T) {
	root := initializedRepo(t)
	claimedAt := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{
				ID:              "W001",
				Kind:            state.WorkImplementation,
				Role:            state.RoleWorker,
				Status:          state.WorkClaimed,
				Title:           "Expired claim",
				ClaimedBy:       "worker-1",
				ClaimedAt:       claimedAt,
				ClaimTTLSeconds: 60,
			},
		}
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(summary.SweptClaims) != 1 || summary.SweptClaims[0] != "W001" {
		t.Fatalf("summary.SweptClaims = %+v, want [W001]", summary.SweptClaims)
	}
	item := loadWork(t, root, "W001")
	if item.Status != state.WorkReady {
		t.Fatalf("status = %q, want %q", item.Status, state.WorkReady)
	}
	if item.ClaimedBy != "" || item.ClaimedAt != "" || item.ClaimTTLSeconds != 0 {
		t.Fatalf("claim fields not cleared: %+v", item)
	}
}

func TestReconcileMarksContractConsumersImpacted(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W001", Consumers: []string{"W002"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Provider", Publishes: []string{"api:v1"}},
			{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Other"},
		}
	})
	appendEvent(t, root, state.Event{
		ID:        "evt-contract.changed-api-v1",
		Type:      "contract.changed",
		Actor:     "workctl",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Payload: map[string]any{
			"contract_id": "api:v1",
			"summary":     "Changed response shape",
		},
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(summary.Impacted) != 1 || summary.Impacted[0] != "W002" {
		t.Fatalf("summary.Impacted = %+v, want [W002]", summary.Impacted)
	}
	if !hasImpactedEvent(t, root, "api:v1", "W002") {
		t.Fatal("expected contract.impacted event for W002")
	}
}

func TestReconcileEmitsImpactForRepeatedContractChanges(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
		}
	})
	appendEvent(t, root, state.Event{
		ID:        "evt-contract.changed-api-v1-1",
		Type:      "contract.changed",
		Actor:     "workctl",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Payload: map[string]any{
			"contract_id": "api:v1",
			"summary":     "Changed response shape",
		},
	})
	if _, err := Run(root); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	appendEvent(t, root, state.Event{
		ID:        "evt-contract.changed-api-v1-2",
		Type:      "contract.changed",
		Actor:     "workctl",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Payload: map[string]any{
			"contract_id": "api:v1",
			"summary":     "Changed request validation",
		},
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if len(summary.Impacted) != 1 || summary.Impacted[0] != "W001" {
		t.Fatalf("summary.Impacted = %+v, want [W001]", summary.Impacted)
	}
	events := impactedEvents(t, root, "api:v1", "W001")
	if len(events) != 2 {
		t.Fatalf("impacted event count = %d, want 2", len(events))
	}
	if events[1].Payload["summary"] != "Changed request validation" {
		t.Fatalf("second impact summary = %q, want %q", events[1].Payload["summary"], "Changed request validation")
	}
	if events[1].Payload["change_event_id"] != "evt-contract.changed-api-v1-2" {
		t.Fatalf("second impact change_event_id = %q, want %q", events[1].Payload["change_event_id"], "evt-contract.changed-api-v1-2")
	}
}

func TestReconcileDoesNotDuplicateImmediateContractImpact(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W000", Consumers: []string{"W001"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
		}
	})
	appendEvent(t, root, state.Event{
		ID:        "evt-contract.changed-api-v1",
		Type:      "contract.changed",
		Actor:     "workctl",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Payload: map[string]any{
			"contract_id": "api:v1",
			"summary":     "Changed response shape",
		},
	})
	appendEvent(t, root, state.Event{
		ID:        "evt-contract.impacted-api-v1-W001",
		Type:      "contract.impacted",
		Actor:     "workctl",
		WorkID:    "W001",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Payload: map[string]any{
			"change_event_id": "evt-contract.changed-api-v1",
			"contract_id":     "api:v1",
			"summary":         "Changed response shape",
			"work_id":         "W001",
		},
	})

	summary, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(summary.Impacted) != 0 {
		t.Fatalf("summary.Impacted = %+v, want none", summary.Impacted)
	}
	if events := impactedEvents(t, root, "api:v1", "W001"); len(events) != 1 {
		t.Fatalf("impacted event count = %d, want 1", len(events))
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

func loadWork(t *testing.T, root string, id string) state.WorkItem {
	t.Helper()
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	for _, item := range st.Work {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("work %q not found", id)
	return state.WorkItem{}
}

func appendEvent(t *testing.T, root string, evt state.Event) {
	t.Helper()
	if err := store.New(root).AppendEvent(evt); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
}

func hasEvent(t *testing.T, root string, eventType string) bool {
	t.Helper()
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	for _, evt := range events {
		if evt.Type == eventType {
			return true
		}
	}
	return false
}

func hasImpactedEvent(t *testing.T, root string, contractID string, workID string) bool {
	t.Helper()
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	for _, evt := range events {
		if evt.Type == "contract.impacted" && evt.WorkID == workID && evt.Payload["contract_id"] == contractID {
			return true
		}
	}
	return false
}

func impactedEvents(t *testing.T, root string, contractID string, workID string) []state.Event {
	t.Helper()
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	var impacted []state.Event
	for _, evt := range events {
		if evt.Type == "contract.impacted" && evt.WorkID == workID && evt.Payload["contract_id"] == contractID {
			impacted = append(impacted, evt)
		}
	}
	return impacted
}
