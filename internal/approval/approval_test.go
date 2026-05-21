package approval

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestApprovalAnswerRecordsApprovalChoice(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Approval{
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
