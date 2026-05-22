package work

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/lifecycle"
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
		nextState := *st
		nextState.Work = append([]state.WorkItem(nil), st.Work...)
		nextState.Work = append(nextState.Work, item)
		if lifecycle.BlockedStatus(item.Status) && len(item.BlockedBy) == 0 {
			return fmt.Errorf("work item %q cannot be %q without explicit blockers", item.ID, item.Status)
		}
		if lifecycle.ExecutableStatus(item.Status) {
			if !lifecycle.DependenciesDone(item, nextState) {
				return fmt.Errorf("work item %q has incomplete dependencies", item.ID)
			}
			if lifecycle.HasUnresolvedBlockers(item, nextState) {
				return fmt.Errorf("work item %q has unresolved blockers", item.ID)
			}
		}
		item.CreatedAt = now
		item.UpdatedAt = now
		st.Work = append(st.Work, item)
		return nil
	})
}

type UpdateInput struct {
	Status          *string
	Title           *string
	Kind            *string
	Role            *string
	DependsOn       *[]string
	BlockedBy       *[]string
	ContextFiles    *[]string
	TargetFiles     *[]string
	TestFiles       *[]string
	AllowedWriteSet *[]string
	Gates           *[]string
	Consumes        *[]string
	Publishes       *[]string
	ClaimTTLSeconds *int
}

func Update(root string, id string, in UpdateInput) error {
	if id == "" {
		return fmt.Errorf("work id is required")
	}
	return mutate(root, id, "work.updated", func(st *state.State, now string) error {
		i := findWorkIndex(*st, id)
		if i < 0 {
			return fmt.Errorf("work item %q not found", id)
		}
		if err := rejectLifecycleCriticalEditWithStatus(st.Work[i], in); err != nil {
			return err
		}
		originalStatus := st.Work[i].Status
		candidate := st.Work[i]
		if in.Status != nil {
			status := state.WorkStatus(*in.Status)
			candidate.Status = status
		}
		if in.Title != nil {
			candidate.Title = *in.Title
		}
		if in.Kind != nil {
			kind := state.WorkKind(*in.Kind)
			if !lifecycle.ValidKind(kind) {
				return fmt.Errorf("invalid work kind %q", kind)
			}
			candidate.Kind = kind
		}
		if in.Role != nil {
			role := state.Role(*in.Role)
			if !lifecycle.ValidRole(role) {
				return fmt.Errorf("invalid work role %q", role)
			}
			candidate.Role = role
		}
		if in.DependsOn != nil {
			candidate.DependsOn = *in.DependsOn
		}
		if in.BlockedBy != nil {
			candidate.BlockedBy = *in.BlockedBy
		}
		if in.ContextFiles != nil {
			candidate.ContextFiles = *in.ContextFiles
		}
		if in.TargetFiles != nil {
			candidate.TargetFiles = *in.TargetFiles
		}
		if in.TestFiles != nil {
			candidate.TestFiles = *in.TestFiles
		}
		if in.AllowedWriteSet != nil {
			candidate.AllowedWriteSet = *in.AllowedWriteSet
		}
		if in.Gates != nil {
			candidate.Gates = *in.Gates
		}
		if in.Consumes != nil {
			candidate.Consumes = *in.Consumes
		}
		if in.Publishes != nil {
			candidate.Publishes = *in.Publishes
		}
		if in.ClaimTTLSeconds != nil {
			candidate.ClaimTTLSeconds = *in.ClaimTTLSeconds
		}
		if err := validateWorkPaths(candidate); err != nil {
			return err
		}
		if err := lifecycleCriticalEditsAllowed(st.Work[i], in); err != nil {
			return err
		}
		nextState := *st
		nextState.Work = append([]state.WorkItem(nil), st.Work...)
		nextState.Work[i] = candidate
		if in.Status != nil {
			if err := lifecycle.GenericStatusTransitionAllowed(originalStatus, candidate.Status, candidate, nextState); err != nil {
				return err
			}
		}
		candidate.UpdatedAt = now
		st.Work[i] = candidate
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
		if item.Role == role && lifecycle.Listable(item, st) {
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
		if !lifecycle.DependenciesDone(st.Work[i], *st) {
			return fmt.Errorf("work item %q has incomplete dependencies", id)
		}
		if lifecycle.HasUnresolvedBlockers(st.Work[i], *st) {
			return fmt.Errorf("work item %q has unresolved blockers", id)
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
	if !lifecycle.RepoLocalPath(evidence.Path) {
		return fmt.Errorf("evidence path %q is not repo-local", evidence.Path)
	}
	return mutate(root, id, "work.submitted", func(st *state.State, now string) error {
		i := findWorkIndex(*st, id)
		if i < 0 {
			return fmt.Errorf("work item %q not found", id)
		}
		if !canSubmit(st.Work[i].Status) {
			return fmt.Errorf("work item %q is %q, not active", id, st.Work[i].Status)
		}
		if !lifecycle.Submittable(st.Work[i], *st) {
			if !lifecycle.DependenciesDone(st.Work[i], *st) {
				return fmt.Errorf("work item %q has incomplete dependencies", id)
			}
			return fmt.Errorf("work item %q has unresolved blockers", id)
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
		if err := lifecycle.CompletionAllowed(st.Work[i], *st); err != nil {
			return err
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
	if err := s.AppendEvent(state.Event{
		ID:        fmt.Sprintf("evt-%s-%s-%d", eventType, workID, time.Now().UTC().UnixNano()),
		Type:      eventType,
		Actor:     "workctl",
		WorkID:    workID,
		CreatedAt: now,
		Payload: map[string]any{
			"work_id": workID,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func validateWorkItem(item state.WorkItem) error {
	if item.ID == "" {
		return fmt.Errorf("work id is required")
	}
	if !lifecycle.ValidKind(item.Kind) {
		return fmt.Errorf("invalid work kind %q", item.Kind)
	}
	if !lifecycle.ValidRole(item.Role) {
		return fmt.Errorf("invalid work role %q", item.Role)
	}
	if !lifecycle.ValidStatus(item.Status) {
		return fmt.Errorf("invalid work status %q", item.Status)
	}
	if lifecycle.TerminalStatus(item.Status) {
		return fmt.Errorf("work status %q cannot be used at creation", item.Status)
	}
	if err := validateWorkPaths(item); err != nil {
		return err
	}
	return nil
}

func validateWorkPaths(item state.WorkItem) error {
	return lifecycle.ValidateWorkItemPaths(item)
}

func lifecycleCriticalEditsAllowed(original state.WorkItem, in UpdateInput) error {
	if in.DependsOn == nil && in.BlockedBy == nil && in.Gates == nil {
		return nil
	}
	switch original.Status {
	case state.WorkPending:
		return nil
	case state.WorkReady:
		if original.ClaimedBy == "" && original.ClaimedAt == "" {
			return nil
		}
	default:
	}
	if in.DependsOn != nil {
		return fmt.Errorf("work item %q cannot edit depends_on after status %q; create follow-up work or move through lifecycle commands", original.ID, original.Status)
	}
	if in.BlockedBy != nil {
		return fmt.Errorf("work item %q cannot edit blocked_by after status %q while unresolved blockers may be required", original.ID, original.Status)
	}
	return fmt.Errorf("work item %q cannot edit gates after status %q because completion requirements are fixed", original.ID, original.Status)
}

func rejectLifecycleCriticalEditWithStatus(original state.WorkItem, in UpdateInput) error {
	if in.Status == nil || (in.DependsOn == nil && in.BlockedBy == nil && in.Gates == nil) {
		return nil
	}
	switch state.WorkStatus(*in.Status) {
	case state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview, state.WorkDone:
		return fmt.Errorf("work item %q cannot combine lifecycle-critical edits with status %q", original.ID, *in.Status)
	default:
		return nil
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
