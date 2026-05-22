package validate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Finding struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	WorkID   string `json:"work_id,omitempty"`
	Target   string `json:"target,omitempty"`
}

type Result struct {
	OK       bool      `json:"ok"`
	Findings []Finding `json:"findings"`
}

func Run(root string) (Result, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return Result{}, err
	}

	validator := validator{root: root, state: st}
	validator.run()

	return Result{OK: !hasErrors(validator.findings), Findings: validator.findings}, nil
}

type validator struct {
	root        string
	state       state.State
	findings    []Finding
	workIDs     map[string]bool
	contractIDs map[string]bool
}

func (v *validator) run() {
	v.workIDs = v.validateWorkItems()
	v.validateWorkReferences()
	v.validateWorkCycles()
	v.validateWorkFiles()
	v.contractIDs = v.validateContracts()
	v.validateContractReferences()
	v.validateIntegrationCoverage()
	v.validateRequiredApprovals()
}

func (v *validator) validateWorkItems() map[string]bool {
	ids := make(map[string]bool, len(v.state.Work))
	for _, item := range v.state.Work {
		if item.ID == "" {
			v.addWorkFinding("work.id_missing", item.ID, "work item is missing an id")
			continue
		}
		if ids[item.ID] {
			v.addWorkFinding("work.id_duplicate", item.ID, fmt.Sprintf("work id %q is duplicated", item.ID))
		}
		ids[item.ID] = true

		if !validStatus(item.Status) {
			v.addWorkFinding("work.status_invalid", item.ID, fmt.Sprintf("work item %q has invalid status %q", item.ID, item.Status))
		}
		if isBlocked(item.Status) && len(item.BlockedBy) == 0 && !hasOpenQuestion(v.state.Questions, item.ID) && !hasPendingApproval(v.state.Approvals) {
			v.addWorkFinding("work.blocker_missing", item.ID, fmt.Sprintf("work item %q is %q but has no blocker, open question, or pending approval", item.ID, item.Status))
		}
	}
	return ids
}

func (v *validator) validateWorkReferences() {
	for _, item := range v.state.Work {
		for _, dep := range item.DependsOn {
			if !v.workIDs[dep] {
				v.addWorkFinding("work.dependency_unknown", item.ID, fmt.Sprintf("work item %q depends on unknown work item %q", item.ID, dep))
			}
		}
		for _, blocker := range item.BlockedBy {
			if !v.workIDs[blocker] {
				v.addWorkFinding("work.blocker_unknown", item.ID, fmt.Sprintf("work item %q is blocked by unknown work item %q", item.ID, blocker))
			}
		}
	}
}

func (v *validator) validateWorkCycles() {
	visiting := map[string]bool{}
	visited := map[string]bool{}
	for _, item := range v.state.Work {
		if item.ID == "" || visited[item.ID] {
			continue
		}
		v.detectCycle(item.ID, visiting, visited)
	}
}

func (v *validator) detectCycle(id string, visiting map[string]bool, visited map[string]bool) bool {
	if visiting[id] {
		v.addWorkFinding("work.dependency_cycle", id, fmt.Sprintf("work dependency graph contains a cycle at %q", id))
		return true
	}
	if visited[id] {
		return false
	}
	item, ok := v.findWork(id)
	if !ok {
		return false
	}
	visiting[id] = true
	for _, dep := range sortedStrings(item.DependsOn) {
		if !v.workIDs[dep] {
			continue
		}
		if v.detectCycle(dep, visiting, visited) {
			break
		}
	}
	visiting[id] = false
	visited[id] = true
	return false
}

func (v *validator) validateWorkFiles() {
	for _, item := range v.state.Work {
		for _, path := range item.ContextFiles {
			if !pathExists(v.root, path) {
				v.addWorkFinding("work.context_missing", item.ID, fmt.Sprintf("work item %q references missing context file %q", item.ID, path))
			}
		}
		for _, path := range item.TargetFiles {
			parent := filepath.Dir(path)
			if parent == "." || parent == "" {
				continue
			}
			if !dirExists(v.root, parent) {
				v.addWorkFinding("work.target_parent_missing", item.ID, fmt.Sprintf("work item %q targets %q but parent directory %q does not exist", item.ID, path, parent))
			}
		}
	}
}

func (v *validator) validateContracts() map[string]bool {
	ids := make(map[string]bool, len(v.state.Contracts))
	for _, contract := range v.state.Contracts {
		if contract.ID == "" {
			v.addTargetFinding("contract.id_missing", "", "contract is missing an id")
			continue
		}
		if ids[contract.ID] {
			v.addTargetFinding("contract.id_duplicate", contract.ID, fmt.Sprintf("contract id %q is duplicated", contract.ID))
		}
		ids[contract.ID] = true
	}
	return ids
}

func (v *validator) validateContractReferences() {
	for _, item := range v.state.Work {
		for _, contractID := range item.Consumes {
			if !v.contractIDs[contractID] {
				v.addWorkFinding("contract.reference_unknown", item.ID, fmt.Sprintf("work item %q consumes unknown contract %q", item.ID, contractID))
			}
		}
		for _, contractID := range item.Publishes {
			if !v.contractIDs[contractID] {
				v.addWorkFinding("contract.reference_unknown", item.ID, fmt.Sprintf("work item %q publishes unknown contract %q", item.ID, contractID))
			}
		}
	}
	for _, contract := range v.state.Contracts {
		if contract.Provider != "" && !v.workIDs[contract.Provider] {
			v.addTargetFinding("contract.provider_unknown", contract.ID, fmt.Sprintf("contract %q has unknown provider work item %q", contract.ID, contract.Provider))
		}
		for _, consumer := range contract.Consumers {
			if !v.workIDs[consumer] {
				v.addTargetFinding("contract.consumer_unknown", contract.ID, fmt.Sprintf("contract %q has unknown consumer work item %q", contract.ID, consumer))
			}
		}
	}
}

func (v *validator) validateIntegrationCoverage() {
	for _, contract := range v.state.Contracts {
		if contract.Provider == "" || len(contract.Consumers) == 0 || !v.contractIDs[contract.ID] {
			continue
		}
		if hasIntegrationCoverage(v.state.Work, contract.ID) {
			continue
		}
		v.addTargetFinding("contract.integration_missing", contract.ID, fmt.Sprintf("contract %q has provider and consumers but no integration work item consumes it", contract.ID))
	}
}

func (v *validator) validateRequiredApprovals() {
	if v.state.Intake.ScopePath != "" && !hasApprovalType(v.state.Approvals, "scope_approval") {
		v.addTargetFinding("approval.scope_missing", "", fmt.Sprintf("scope artifact %q requires a scope_approval approval", v.state.Intake.ScopePath))
	}
	if v.state.Intake.PlanPath != "" && !hasApprovalType(v.state.Approvals, "plan_approval") {
		v.addTargetFinding("approval.plan_missing", "", fmt.Sprintf("plan artifact %q requires a plan_approval approval", v.state.Intake.PlanPath))
	}
}

func (v *validator) addWorkFinding(code string, workID string, message string) {
	v.findings = append(v.findings, Finding{
		Severity: "error",
		Code:     code,
		WorkID:   workID,
		Target:   workID,
		Message:  message,
	})
}

func (v *validator) addTargetFinding(code string, target string, message string) {
	v.findings = append(v.findings, Finding{
		Severity: "error",
		Code:     code,
		Target:   target,
		Message:  message,
	})
}

func (v *validator) findWork(id string) (state.WorkItem, bool) {
	for _, item := range v.state.Work {
		if item.ID == id {
			return item, true
		}
	}
	return state.WorkItem{}, false
}

func hasIntegrationCoverage(items []state.WorkItem, contractID string) bool {
	for _, item := range items {
		if item.Kind != state.WorkIntegration {
			continue
		}
		for _, consumed := range item.Consumes {
			if consumed == contractID {
				return true
			}
		}
	}
	return false
}

func hasErrors(findings []Finding) bool {
	for _, finding := range findings {
		if finding.Severity == "error" {
			return true
		}
	}
	return false
}

func validStatus(status state.WorkStatus) bool {
	switch status {
	case state.WorkPending, state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkBlockedOnQuestion, state.WorkBlockedOnApproval, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview, state.WorkDone, state.WorkFailed, state.WorkAbandoned:
		return true
	default:
		return false
	}
}

func isBlocked(status state.WorkStatus) bool {
	return status == state.WorkBlockedOnQuestion || status == state.WorkBlockedOnApproval
}

func hasOpenQuestion(questions []state.Question, workID string) bool {
	for _, question := range questions {
		if question.WorkID == workID && question.Status != "answered" {
			return true
		}
	}
	return false
}

func hasPendingApproval(approvals []state.Approval) bool {
	for _, approval := range approvals {
		if approval.Status == "pending" {
			return true
		}
	}
	return false
}

func hasApprovalType(approvals []state.Approval, approvalType string) bool {
	for _, approval := range approvals {
		if approval.Type == approvalType {
			return true
		}
	}
	return false
}

func pathExists(root string, path string) bool {
	checkPath := path
	if !filepath.IsAbs(checkPath) {
		checkPath = filepath.Join(root, path)
	}
	_, err := os.Stat(checkPath)
	return err == nil
}

func dirExists(root string, path string) bool {
	checkPath := path
	if !filepath.IsAbs(checkPath) {
		checkPath = filepath.Join(root, path)
	}
	stat, err := os.Stat(checkPath)
	return err == nil && stat.IsDir()
}

func sortedStrings(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}
