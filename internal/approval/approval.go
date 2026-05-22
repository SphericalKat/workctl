package approval

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/lifecycle"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

func Create(root string, approval state.Approval) (state.Approval, error) {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return state.Approval{}, err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return state.Approval{}, err
	}

	if approval.ID == "" {
		approval.ID = generatedID("approval")
	}
	if hasApprovalID(st.Approvals, approval.ID) {
		return state.Approval{}, fmt.Errorf("approval %q already exists", approval.ID)
	}
	if len(approval.Options) == 0 {
		approval.Options = []string{"approve", "reject"}
	}
	if !lifecycle.RepoLocalPath(approval.Artifact) {
		return state.Approval{}, fmt.Errorf("approval artifact path %q is not repo-local", approval.Artifact)
	}
	approval.Status = "pending"
	st.Approvals = append(st.Approvals, approval)
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-approval-created-" + approval.ID,
		Type:      "approval.created",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"approval_id": approval.ID,
			"type":        approval.Type,
		},
	}); err != nil {
		return state.Approval{}, err
	}
	if err := s.SaveState(st); err != nil {
		return state.Approval{}, err
	}
	return approval, nil
}

func hasApprovalID(approvals []state.Approval, id string) bool {
	for _, approval := range approvals {
		if approval.ID == id {
			return true
		}
	}
	return false
}

func List(root string) ([]state.Approval, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	return st.Approvals, nil
}

func Answer(root string, id string, choice string) error {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return err
	}

	found := false
	for i := range st.Approvals {
		if st.Approvals[i].ID != id {
			continue
		}
		if st.Approvals[i].Status == "answered" {
			return fmt.Errorf("approval %q already answered", id)
		}
		if !contains(st.Approvals[i].Options, choice) {
			return fmt.Errorf("choice %q is not a valid option", choice)
		}
		st.Approvals[i].Status = "answered"
		st.Approvals[i].Answer = choice
		if st.Approvals[i].Type == "scope_approval" && choice == "approve" {
			st.Intake.Status = "scope_approved"
		}
		if st.Approvals[i].Type == "plan_approval" && choice == "approve" {
			st.Intake.Status = "plan_approved"
		}
		found = true
		break
	}
	if !found {
		return fmt.Errorf("approval %q not found", id)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-approval-answered-" + id,
		Type:      "approval.answered",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"approval_id": id,
			"choice":      choice,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

func generatedID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
}
