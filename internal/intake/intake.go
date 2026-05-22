package intake

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

const (
	statusQuestioning   = "questioning"
	statusScopeApproved = "scope_approved"
	statusPlanApproved  = "plan_approved"
	scopeApprovalID     = "scope-approval"
	scopeApprovalType   = "scope_approval"
	planApprovalID      = "plan-approval"
	planApprovalType    = "plan_approval"
	scopePath           = ".workctl/artifacts/scope.md"
	planPath            = ".workctl/artifacts/plan.md"
)

func Start(root string, seed string) error {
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

	now := time.Now().UTC().Format(time.RFC3339)
	st.Intake = state.Intake{
		ID:        "intake",
		Seed:      seed,
		Status:    statusQuestioning,
		StartedAt: now,
	}
	if err := s.AppendEvent(state.Event{
		ID:        "evt-intake-started",
		Type:      "intake.started",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"seed": seed,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func Status(root string) (state.Intake, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return state.Intake{}, err
	}
	return st.Intake, nil
}

func DraftScope(root string, body string) (string, error) {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return "", err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(filepath.Join(root, scopePath), []byte(body), 0644); err != nil {
		return "", fmt.Errorf("writing scope: %w", err)
	}

	st.Intake.ScopePath = scopePath
	upsertScopeApproval(&st)
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-scope-drafted",
		Type:      "scope.drafted",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"path": scopePath,
		},
	}); err != nil {
		return "", err
	}
	return scopePath, s.SaveState(st)
}

func ApproveScope(root string) error {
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
		if st.Approvals[i].Type == scopeApprovalType {
			st.Approvals[i].Status = "answered"
			st.Approvals[i].Answer = "approve"
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("scope approval not found")
	}
	st.Intake.Status = statusScopeApproved
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-scope-approved",
		Type:      "scope.approved",
		Actor:     "workctl",
		CreatedAt: now,
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func DraftPlan(root string, body string) (string, error) {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return "", err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(filepath.Join(root, planPath), []byte(body), 0644); err != nil {
		return "", fmt.Errorf("writing plan: %w", err)
	}

	st.Intake.PlanPath = planPath
	upsertPlanApproval(&st)
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-plan-drafted",
		Type:      "plan.drafted",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"path": planPath,
		},
	}); err != nil {
		return "", err
	}
	return planPath, s.SaveState(st)
}

func ApprovePlan(root string) error {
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
		if st.Approvals[i].Type == planApprovalType {
			st.Approvals[i].Status = "answered"
			st.Approvals[i].Answer = "approve"
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("plan approval not found")
	}
	st.Intake.Status = statusPlanApproved
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-plan-approved",
		Type:      "plan.approved",
		Actor:     "workctl",
		CreatedAt: now,
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func upsertScopeApproval(st *state.State) {
	for i := range st.Approvals {
		if st.Approvals[i].Type == scopeApprovalType {
			st.Approvals[i].Status = "pending"
			st.Approvals[i].Artifact = scopePath
			st.Approvals[i].Options = []string{"approve", "reject"}
			return
		}
	}
	st.Approvals = append(st.Approvals, state.Approval{
		ID:       scopeApprovalID,
		Type:     scopeApprovalType,
		Status:   "pending",
		Title:    "Approve scope",
		Artifact: scopePath,
		Options:  []string{"approve", "reject"},
	})
}

func upsertPlanApproval(st *state.State) {
	for i := range st.Approvals {
		if st.Approvals[i].Type == planApprovalType {
			st.Approvals[i].Status = "pending"
			st.Approvals[i].Artifact = planPath
			st.Approvals[i].Options = []string{"approve", "revise"}
			return
		}
	}
	st.Approvals = append(st.Approvals, state.Approval{
		ID:       planApprovalID,
		Type:     planApprovalType,
		Status:   "pending",
		Title:    "Approve plan",
		Artifact: planPath,
		Options:  []string{"approve", "revise"},
	})
}
