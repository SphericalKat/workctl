package lifecycle

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
)

type GateStatus string

const (
	GateMissing GateStatus = "missing"
	GatePassed  GateStatus = "passed"
	GateFailed  GateStatus = "failed"
)

func TerminalStatus(status state.WorkStatus) bool {
	return status == state.WorkDone || status == state.WorkFailed || status == state.WorkAbandoned
}

func ValidStatus(status state.WorkStatus) bool {
	switch status {
	case state.WorkPending, state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkBlockedOnQuestion, state.WorkBlockedOnApproval, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview, state.WorkDone, state.WorkFailed, state.WorkAbandoned:
		return true
	default:
		return false
	}
}

func ValidKind(kind state.WorkKind) bool {
	switch kind {
	case state.WorkResearch, state.WorkSpec, state.WorkImplementation, state.WorkIntegration, state.WorkConformance, state.WorkReview, state.WorkScout, state.WorkCleanup:
		return true
	default:
		return false
	}
}

func ValidRole(role state.Role) bool {
	switch role {
	case state.RoleCoordinator, state.RolePlanner, state.RoleWorker, state.RoleReviewer, state.RoleScout:
		return true
	default:
		return false
	}
}

func BlockedStatus(status state.WorkStatus) bool {
	return status == state.WorkBlockedOnQuestion || status == state.WorkBlockedOnApproval
}

func ActiveStatus(status state.WorkStatus) bool {
	switch status {
	case state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview:
		return true
	default:
		return false
	}
}

func ExecutableStatus(status state.WorkStatus) bool {
	switch status {
	case state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview:
		return true
	default:
		return false
	}
}

func Claimable(item state.WorkItem, st state.State) bool {
	return item.Status == state.WorkReady && DependenciesDone(item, st) && !HasUnresolvedBlockers(item, st)
}

func Listable(item state.WorkItem, st state.State) bool {
	return item.Status == state.WorkReady && WorkItemPathsValid(item) && DependenciesDone(item, st) && !HasUnresolvedBlockers(item, st)
}

func Submittable(item state.WorkItem, st state.State) bool {
	switch item.Status {
	case state.WorkClaimed, state.WorkImplementing, state.WorkVerifying:
		return DependenciesDone(item, st) && !HasUnresolvedBlockers(item, st)
	default:
		return false
	}
}

func GateAllowed(item state.WorkItem, st state.State) error {
	if TerminalStatus(item.Status) {
		return fmt.Errorf("work item %q is %q and cannot run gates", item.ID, item.Status)
	}
	switch item.Status {
	case state.WorkReady, state.WorkClaimed, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview:
	default:
		return fmt.Errorf("work item %q is %q, not executable", item.ID, item.Status)
	}
	if !DependenciesDone(item, st) {
		return fmt.Errorf("work item %q has incomplete dependencies", item.ID)
	}
	if HasUnresolvedBlockers(item, st) {
		return fmt.Errorf("work item %q has unresolved blockers", item.ID)
	}
	return nil
}

func CompletionAllowed(item state.WorkItem, st state.State) error {
	if item.Status != state.WorkNeedsReview {
		return fmt.Errorf("work item %q is %q, not needs_review", item.ID, item.Status)
	}
	if len(item.Evidence) == 0 {
		return fmt.Errorf("work item %q requires evidence before completion", item.ID)
	}
	if !DependenciesDone(item, st) {
		return fmt.Errorf("work item %q has incomplete dependencies", item.ID)
	}
	if HasUnresolvedBlockers(item, st) {
		return fmt.Errorf("work item %q has unresolved blockers", item.ID)
	}
	for _, gate := range item.Gates {
		if LatestRequiredGateStatus(st.Gates, item.ID, gate) != GatePassed {
			return fmt.Errorf("work item %q requires latest passing gate %q", item.ID, gate)
		}
	}
	return nil
}

func GenericStatusTransitionAllowed(current, next state.WorkStatus, candidate state.WorkItem, st state.State) error {
	if !ValidStatus(next) {
		return fmt.Errorf("invalid work status %q", next)
	}
	if current == next {
		return nil
	}
	if TerminalStatus(current) {
		return fmt.Errorf("work item %q is terminal and cannot be reopened with work update", candidate.ID)
	}
	switch next {
	case state.WorkClaimed:
		return fmt.Errorf("work status %q must use work claim", next)
	case state.WorkNeedsReview:
		return fmt.Errorf("work status %q must use work submit", next)
	case state.WorkDone:
		return fmt.Errorf("work status %q must use work complete after evidence and required gates pass", next)
	}
	if !state.CanTransition(current, next) {
		return fmt.Errorf("illegal work status transition %q -> %q", current, next)
	}
	if BlockedStatus(next) && len(candidate.BlockedBy) == 0 {
		return fmt.Errorf("work item %q cannot be %q without explicit blockers", candidate.ID, next)
	}
	if ExecutableStatus(next) {
		if !DependenciesDone(candidate, st) {
			return fmt.Errorf("work item %q has incomplete dependencies", candidate.ID)
		}
		if HasUnresolvedBlockers(candidate, st) {
			return fmt.Errorf("work item %q has unresolved blockers", candidate.ID)
		}
	}
	return nil
}

func DoneWorkIDs(items []state.WorkItem) map[string]bool {
	done := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Status == state.WorkDone {
			done[item.ID] = true
		}
	}
	return done
}

func DependenciesDone(item state.WorkItem, st state.State) bool {
	done := DoneWorkIDs(st.Work)
	for _, id := range item.DependsOn {
		if !done[id] {
			return false
		}
	}
	return true
}

func HasUnresolvedBlockers(item state.WorkItem, st state.State) bool {
	return len(UnresolvedBlockers(item, st)) > 0
}

func UnresolvedBlockers(item state.WorkItem, st state.State) []string {
	unresolved := make([]string, 0, len(item.BlockedBy))
	for _, blocker := range item.BlockedBy {
		if BlockerResolved(blocker, st) {
			continue
		}
		unresolved = append(unresolved, blocker)
	}
	return unresolved
}

func BlockerResolved(blocker string, st state.State) bool {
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

func BlockedStatusFor(blocker string, st state.State) state.WorkStatus {
	if strings.HasPrefix(blocker, "question:") {
		return state.WorkBlockedOnQuestion
	}
	if strings.HasPrefix(blocker, "approval:") {
		return state.WorkBlockedOnApproval
	}
	if questionExists(st.Questions, blocker) {
		return state.WorkBlockedOnQuestion
	}
	if approvalExists(st.Approvals, blocker) {
		return state.WorkBlockedOnApproval
	}
	return state.WorkPending
}

func LatestRequiredGateStatus(gates []state.GateRun, workID string, gate string) GateStatus {
	latestIndex := -1
	var latest state.GateRun
	for i, run := range gates {
		if run.WorkID != workID || !gateMatches(run, gate) {
			continue
		}
		if latestIndex < 0 || gateRunAfter(run, latest, i, latestIndex) {
			latestIndex = i
			latest = run
		}
	}
	if latestIndex < 0 {
		return GateMissing
	}
	if latest.Status == "passed" && latest.ExitCode == 0 {
		return GatePassed
	}
	return GateFailed
}

func RepoLocalPath(path string) bool {
	if path == "" || filepath.IsAbs(path) {
		return path == ""
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func ValidateRepoLocalPaths(label string, paths []string) error {
	for _, path := range paths {
		if !RepoLocalPath(path) {
			return fmt.Errorf("%s path %q is not repo-local", label, path)
		}
	}
	return nil
}

func WorkItemPathsValid(item state.WorkItem) bool {
	return ValidateWorkItemPaths(item) == nil
}

func ValidateWorkItemPaths(item state.WorkItem) error {
	if err := ValidateRepoLocalPaths("context", item.ContextFiles); err != nil {
		return err
	}
	if err := ValidateRepoLocalPaths("target", item.TargetFiles); err != nil {
		return err
	}
	if err := ValidateRepoLocalPaths("test", item.TestFiles); err != nil {
		return err
	}
	if err := ValidateRepoLocalPaths("allowed-write", item.AllowedWriteSet); err != nil {
		return err
	}
	for _, evidence := range item.Evidence {
		if !RepoLocalPath(evidence.Path) {
			return fmt.Errorf("evidence path %q is not repo-local", evidence.Path)
		}
	}
	return nil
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
			return approval.Status == "answered"
		}
	}
	return false
}

func gateMatches(run state.GateRun, gate string) bool {
	return run.Command == gate || run.ID == gate
}

func gateRunAfter(run state.GateRun, latest state.GateRun, runIndex int, latestIndex int) bool {
	runTime, runErr := time.Parse(time.RFC3339, run.FinishedAt)
	latestTime, latestErr := time.Parse(time.RFC3339, latest.FinishedAt)
	if runErr == nil && latestErr == nil && !runTime.Equal(latestTime) {
		return runTime.After(latestTime)
	}
	if runErr == nil && latestErr != nil {
		return true
	}
	if runErr != nil && latestErr == nil {
		return false
	}
	return runIndex > latestIndex
}
