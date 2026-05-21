package work

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

func Create(root string, item state.WorkItem) error {
	if err := validateWorkItem(item); err != nil {
		return err
	}
	return mutate(root, item.ID, "work.created", func(st *state.State, now string) error {
		if findWorkIndex(*st, item.ID) >= 0 {
			return fmt.Errorf("work item %q already exists", item.ID)
		}
		item.CreatedAt = now
		item.UpdatedAt = now
		st.Work = append(st.Work, item)
		return nil
	})
}

func Next(root string, role state.Role) ([]state.WorkItem, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	var items []state.WorkItem
	for _, item := range st.Work {
		if item.Role == role && item.Status == state.WorkReady {
			items = append(items, item)
		}
	}
	return items, nil
}

func Claim(root string, id string, agent string) error {
	if id == "" {
		return fmt.Errorf("work id is required")
	}
	if agent == "" {
		return fmt.Errorf("agent is required")
	}
	return mutate(root, id, "work.claimed", func(st *state.State, now string) error {
		i := findWorkIndex(*st, id)
		if i < 0 {
			return fmt.Errorf("work item %q not found", id)
		}
		if st.Work[i].Status != state.WorkReady {
			return fmt.Errorf("work item %q is %q, not ready", id, st.Work[i].Status)
		}
		st.Work[i].Status = state.WorkClaimed
		st.Work[i].ClaimedBy = agent
		st.Work[i].ClaimedAt = now
		st.Work[i].UpdatedAt = now
		return nil
	})
}

func Context(root string, id string) (state.WorkItem, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return state.WorkItem{}, err
	}
	i := findWorkIndex(st, id)
	if i < 0 {
		return state.WorkItem{}, fmt.Errorf("work item %q not found", id)
	}
	return st.Work[i], nil
}

func Submit(root string, id string, evidence state.Evidence) error {
	if id == "" {
		return fmt.Errorf("work id is required")
	}
	if evidence.Type == "" {
		return fmt.Errorf("evidence type is required")
	}
	if evidence.Summary == "" && evidence.Path == "" {
		return fmt.Errorf("evidence summary or path is required")
	}
	return mutate(root, id, "work.submitted", func(st *state.State, now string) error {
		i := findWorkIndex(*st, id)
		if i < 0 {
			return fmt.Errorf("work item %q not found", id)
		}
		if !canSubmit(st.Work[i].Status) {
			return fmt.Errorf("work item %q is %q, not active", id, st.Work[i].Status)
		}
		evidence.CreatedAt = now
		st.Work[i].Evidence = append(st.Work[i].Evidence, evidence)
		st.Work[i].Status = state.WorkNeedsReview
		st.Work[i].UpdatedAt = now
		return nil
	})
}

func Complete(root string, id string) error {
	if id == "" {
		return fmt.Errorf("work id is required")
	}
	return mutate(root, id, "work.completed", func(st *state.State, now string) error {
		i := findWorkIndex(*st, id)
		if i < 0 {
			return fmt.Errorf("work item %q not found", id)
		}
		if st.Work[i].Status != state.WorkNeedsReview {
			return fmt.Errorf("work item %q is %q, not needs_review", id, st.Work[i].Status)
		}
		for _, gate := range st.Work[i].Gates {
			if !hasPassingGate(st.Gates, id, gate) {
				return fmt.Errorf("work item %q requires passing gate %q", id, gate)
			}
		}
		st.Work[i].Status = state.WorkDone
		st.Work[i].UpdatedAt = now
		return nil
	})
}

func mutate(root string, workID string, eventType string, fn func(*state.State, string) error) error {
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
	if err := fn(&st, now); err != nil {
		return err
	}
	if err := s.SaveState(st); err != nil {
		return err
	}
	return s.AppendEvent(state.Event{
		ID:        fmt.Sprintf("evt-%s-%s-%d", eventType, workID, time.Now().UTC().UnixNano()),
		Type:      eventType,
		Actor:     "workctl",
		WorkID:    workID,
		CreatedAt: now,
		Payload: map[string]any{
			"work_id": workID,
		},
	})
}

func validateWorkItem(item state.WorkItem) error {
	if item.ID == "" {
		return fmt.Errorf("work id is required")
	}
	if !validKind(item.Kind) {
		return fmt.Errorf("invalid work kind %q", item.Kind)
	}
	if !validRole(item.Role) {
		return fmt.Errorf("invalid work role %q", item.Role)
	}
	if !validStatus(item.Status) {
		return fmt.Errorf("invalid work status %q", item.Status)
	}
	return nil
}

func validKind(kind state.WorkKind) bool {
	switch kind {
	case state.WorkResearch, state.WorkSpec, state.WorkImplementation, state.WorkIntegration, state.WorkConformance, state.WorkReview, state.WorkScout, state.WorkCleanup:
		return true
	default:
		return false
	}
}

func validRole(role state.Role) bool {
	switch role {
	case state.RoleCoordinator, state.RolePlanner, state.RoleWorker, state.RoleReviewer, state.RoleScout:
		return true
	default:
		return false
	}
}

func validStatus(status state.WorkStatus) bool {
	switch status {
	case state.WorkPending, state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkBlockedOnQuestion, state.WorkBlockedOnApproval, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview, state.WorkDone, state.WorkFailed, state.WorkAbandoned:
		return true
	default:
		return false
	}
}

func findWorkIndex(st state.State, id string) int {
	for i := range st.Work {
		if st.Work[i].ID == id {
			return i
		}
	}
	return -1
}

func canSubmit(status state.WorkStatus) bool {
	switch status {
	case state.WorkClaimed, state.WorkImplementing, state.WorkVerifying:
		return true
	default:
		return false
	}
}

func hasPassingGate(gates []state.GateRun, workID string, gate string) bool {
	for _, run := range gates {
		if run.WorkID != workID || run.Status != "passed" || run.ExitCode != 0 {
			continue
		}
		if run.Command == gate || run.ID == gate {
			return true
		}
	}
	return false
}
