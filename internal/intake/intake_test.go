package intake

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestIntakeStartCreatesIntakeAndScopeApproval(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if err := Start(root, "Build workctl"); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	scopePath, err := DraftScope(root, "Initial scope")
	if err != nil {
		t.Fatalf("DraftScope() error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Intake.Status != "questioning" {
		t.Fatalf("Intake.Status = %q, want %q", st.Intake.Status, "questioning")
	}
	if st.Intake.ScopePath != ".workctl/artifacts/scope.md" {
		t.Fatalf("Intake.ScopePath = %q, want %q", st.Intake.ScopePath, ".workctl/artifacts/scope.md")
	}
	if scopePath != ".workctl/artifacts/scope.md" {
		t.Fatalf("DraftScope() path = %q, want %q", scopePath, ".workctl/artifacts/scope.md")
	}
	if _, err := os.Stat(filepath.Join(root, ".workctl", "artifacts", "scope.md")); err != nil {
		t.Fatalf("expected scope artifact: %v", err)
	}
	if !hasPendingScopeApproval(st.Approvals) {
		t.Fatalf("expected pending scope_approval, approvals = %#v", st.Approvals)
	}

	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !hasEventType(events, "intake.started") {
		t.Fatalf("expected intake.started event, events = %#v", events)
	}
}

func TestDraftPlanCreatesPlanApprovalAndApprovePlanAnswersIt(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	planPath, err := DraftPlan(root, "Planned work graph")
	if err != nil {
		t.Fatalf("DraftPlan() error = %v", err)
	}
	if planPath != ".workctl/artifacts/plan.md" {
		t.Fatalf("DraftPlan() path = %q, want .workctl/artifacts/plan.md", planPath)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Intake.PlanPath != ".workctl/artifacts/plan.md" {
		t.Fatalf("Intake.PlanPath = %q, want .workctl/artifacts/plan.md", st.Intake.PlanPath)
	}
	if !hasPendingApproval(st.Approvals, "plan_approval") {
		t.Fatalf("expected pending plan_approval, approvals = %#v", st.Approvals)
	}
	if _, err := os.Stat(filepath.Join(root, ".workctl", "artifacts", "plan.md")); err != nil {
		t.Fatalf("expected plan artifact: %v", err)
	}

	if err := ApprovePlan(root); err != nil {
		t.Fatalf("ApprovePlan() error = %v", err)
	}
	st, err = store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	for _, approval := range st.Approvals {
		if approval.Type == "plan_approval" && (approval.Status != "answered" || approval.Answer != "approve") {
			t.Fatalf("plan approval not answered with approve: %+v", approval)
		}
	}
}

func hasPendingScopeApproval(approvals []state.Approval) bool {
	return hasPendingApproval(approvals, "scope_approval")
}

func hasPendingApproval(approvals []state.Approval, typ string) bool {
	for _, approval := range approvals {
		if approval.Type == typ && approval.Status == "pending" {
			return true
		}
	}
	return false
}

func hasEventType(events []state.Event, typ string) bool {
	for _, event := range events {
		if event.Type == typ {
			return true
		}
	}
	return false
}
