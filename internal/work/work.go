package work

import (
	"fmt"
	"strings"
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
		if in.Status != nil {
			status := state.WorkStatus(*in.Status)
			if !validStatus(status) {
				return fmt.Errorf("invalid work status %q", status)
			}
			if status == state.WorkDone {
				return fmt.Errorf("work status %q must use work complete after evidence and required gates pass", status)
			}
			if status != st.Work[i].Status && !state.CanTransition(st.Work[i].Status, status) {
				return fmt.Errorf("illegal work status transition %q -> %q", st.Work[i].Status, status)
			}
			st.Work[i].Status = status
		}
		if in.Title != nil {
			st.Work[i].Title = *in.Title
		}
		if in.Kind != nil {
			kind := state.WorkKind(*in.Kind)
			if !validKind(kind) {
				return fmt.Errorf("invalid work kind %q", kind)
			}
			st.Work[i].Kind = kind
		}
		if in.Role != nil {
			role := state.Role(*in.Role)
			if !validRole(role) {
				return fmt.Errorf("invalid work role %q", role)
			}
			st.Work[i].Role = role
		}
		if in.DependsOn != nil {
			st.Work[i].DependsOn = *in.DependsOn
		}
		if in.BlockedBy != nil {
			st.Work[i].BlockedBy = *in.BlockedBy
		}
		if in.ContextFiles != nil {
			st.Work[i].ContextFiles = *in.ContextFiles
		}
		if in.TargetFiles != nil {
			st.Work[i].TargetFiles = *in.TargetFiles
		}
		if in.TestFiles != nil {
			st.Work[i].TestFiles = *in.TestFiles
		}
		if in.AllowedWriteSet != nil {
			st.Work[i].AllowedWriteSet = *in.AllowedWriteSet
		}
		if in.Gates != nil {
			st.Work[i].Gates = *in.Gates
		}
		if in.Consumes != nil {
			st.Work[i].Consumes = *in.Consumes
		}
		if in.Publishes != nil {
			st.Work[i].Publishes = *in.Publishes
		}
		if in.ClaimTTLSeconds != nil {
			st.Work[i].ClaimTTLSeconds = *in.ClaimTTLSeconds
		}
		st.Work[i].UpdatedAt = now
		return nil
	})
}

func Next(root string, role state.Role) ([]state.WorkItem, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	var items []state.WorkItem
	done := doneWork(st.Work)
	for _, item := range st.Work {
		if item.Role == role && item.Status == state.WorkReady && dependenciesDone(item.DependsOn, done) && !hasUnresolvedBlockers(item, st) {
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
		if !dependenciesDone(st.Work[i].DependsOn, doneWork(st.Work)) {
			return fmt.Errorf("work item %q has incomplete dependencies", id)
		}
		if hasUnresolvedBlockers(st.Work[i], *st) {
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
		if len(st.Work[i].Evidence) == 0 {
			return fmt.Errorf("work item %q requires evidence before completion", id)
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
	if !validKind(item.Kind) {
		return fmt.Errorf("invalid work kind %q", item.Kind)
	}
	if !validRole(item.Role) {
		return fmt.Errorf("invalid work role %q", item.Role)
	}
	if !validStatus(item.Status) {
		return fmt.Errorf("invalid work status %q", item.Status)
	}
	if isTerminalStatus(item.Status) {
		return fmt.Errorf("work status %q cannot be used at creation", item.Status)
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

func doneWork(items []state.WorkItem) map[string]bool {
	done := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Status == state.WorkDone {
			done[item.ID] = true
		}
	}
	return done
}

func dependenciesDone(dependsOn []string, done map[string]bool) bool {
	for _, id := range dependsOn {
		if !done[id] {
			return false
		}
	}
	return true
}

func hasUnresolvedBlockers(item state.WorkItem, st state.State) bool {
	for _, blocker := range item.BlockedBy {
		if !blockerResolved(blocker, st) {
			return true
		}
	}
	return false
}

func blockerResolved(blocker string, st state.State) bool {
	if strings.HasPrefix(blocker, "question:") {
		return questionAnswered(st.Questions, strings.TrimPrefix(blocker, "question:"))
	}
	if strings.HasPrefix(blocker, "approval:") {
		return approvalAnswered(st.Approvals, strings.TrimPrefix(blocker, "approval:"))
	}
	if questionExists(st.Questions, blocker) {
		return questionAnswered(st.Questions, blocker)
	}
	if approvalExists(st.Approvals, blocker) {
		return approvalAnswered(st.Approvals, blocker)
	}
	for _, item := range st.Work {
		if item.ID == blocker {
			return item.Status == state.WorkDone
		}
	}
	return false
}

func questionExists(questions []state.Question, id string) bool {
	for _, question := range questions {
		if question.ID == id {
			return true
		}
	}
	return false
}

func questionAnswered(questions []state.Question, id string) bool {
	for _, question := range questions {
		if question.ID == id {
			return question.Status == "answered"
		}
	}
	return false
}

func approvalExists(approvals []state.Approval, id string) bool {
	for _, approval := range approvals {
		if approval.ID == id {
			return true
		}
	}
	return false
}

func approvalAnswered(approvals []state.Approval, id string) bool {
	for _, approval := range approvals {
		if approval.ID == id {
			return approval.Status != "pending"
		}
	}
	return false
}

func isTerminalStatus(status state.WorkStatus) bool {
	return status == state.WorkDone || status == state.WorkFailed || status == state.WorkAbandoned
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
