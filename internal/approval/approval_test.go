package approval

import (
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestApprovalCreateReturnsGeneratedID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	created, err := Create(root, state.Approval{
		Type:  "plan_approval",
		Title: "Approve plan",
	})

	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !strings.HasPrefix(created.ID, "approval-") {
		t.Fatalf("created ID = %q, want approval-*", created.ID)
	}
	if created.Status != "pending" {
		t.Fatalf("created Status = %q, want pending", created.Status)
	}
}

func TestApprovalCreateRejectsDuplicateID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := Create(root, state.Approval{
		ID:    "a1",
		Type:  "plan_approval",
		Title: "Approve plan",
	}); err != nil {
		t.Fatalf("Create() first error = %v", err)
	}

	_, err := Create(root, state.Approval{
		ID:    "a1",
		Type:  "scope_approval",
		Title: "Approve scope",
	})

	if err == nil {
		t.Fatal("Create() duplicate error = nil, want error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Approvals) != 1 {
		t.Fatalf("Approvals length = %d, want 1", len(st.Approvals))
	}
}

func TestApprovalAnswerRecordsApprovalChoice(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := Create(root, state.Approval{
		ID:      "a1",
		Type:    "scope_approval",
		Title:   "Approve scope",
		Options: []string{"approve", "reject"},
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := Answer(root, "a1", "approve"); err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Approvals) != 1 {
		t.Fatalf("Approvals length = %d, want 1", len(st.Approvals))
	}
	if st.Approvals[0].Status != "answered" {
		t.Fatalf("Approval.Status = %q, want %q", st.Approvals[0].Status, "answered")
	}
	if st.Approvals[0].Answer != "approve" {
		t.Fatalf("Approval.Answer = %q, want %q", st.Approvals[0].Answer, "approve")
	}
}

func TestApprovalAnswerRejectsChoicesOutsideOptions(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := Create(root, state.Approval{
		ID:      "a1",
		Type:    "plan_approval",
		Title:   "Approve plan",
		Options: []string{"approve", "revise"},
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := Answer(root, "a1", "approved"); err == nil {
		t.Fatal("Answer() error = nil, want invalid choice error")
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Approvals[0].Status != "pending" || st.Approvals[0].Answer != "" {
		t.Fatalf("approval changed after invalid answer: %+v", st.Approvals[0])
	}
}

func TestApprovalAnswerRejectsAlreadyAnsweredApproval(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := Create(root, state.Approval{
		ID:      "a1",
		Type:    "plan_approval",
		Title:   "Approve plan",
		Options: []string{"approve", "reject"},
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := Answer(root, "a1", "approve"); err != nil {
		t.Fatalf("Answer() first error = %v", err)
	}

	err := Answer(root, "a1", "reject")

	if err == nil {
		t.Fatal("Answer() second error = nil, want already answered error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Approvals[0].Answer != "approve" {
		t.Fatalf("Approval.Answer = %q, want original approve", st.Approvals[0].Answer)
	}
}

func TestApprovalCreateRejectsUnsafeArtifactPath(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	_, err := Create(root, state.Approval{
		ID:       "a1",
		Type:     "plan_approval",
		Title:    "Approve plan",
		Artifact: "../plan.md",
	})

	if err == nil {
		t.Fatal("Create() error = nil, want unsafe artifact path error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Approvals) != 0 {
		t.Fatalf("Approvals length = %d, want 0", len(st.Approvals))
	}
}

func TestApprovalAnswerApprovesScopeIntake(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Intake = state.Intake{ID: "intake", Status: "questioning"}
	st.Approvals = append(st.Approvals, state.Approval{
		ID:      "scope-approval",
		Type:    "scope_approval",
		Status:  "pending",
		Title:   "Approve scope",
		Options: []string{"approve", "reject"},
	})
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	if err := Answer(root, "scope-approval", "approve"); err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	st, err = s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Intake.Status != "scope_approved" {
		t.Fatalf("Intake.Status = %q, want %q", st.Intake.Status, "scope_approved")
	}
}
