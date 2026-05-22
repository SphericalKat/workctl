package validate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	questions   map[string]state.Question
	approvals   map[string]state.Approval
	contractIDs map[string]bool
}

func (v *validator) run() {
	v.questions = questionsByID(v.state.Questions)
	v.approvals = approvalsByID(v.state.Approvals)
	v.validateIntakePaths()
	v.workIDs = v.validateWorkItems()
	v.validateQuestions()
	v.validateWorkReferences()
	v.validateWorkCycles()
	v.validateWorkFiles()
	v.validateAllowedWriteConflicts()
	v.contractIDs = v.validateContracts()
	v.validateContractReferences()
	v.validateIntegrationCoverage()
	v.validateRequiredApprovals()
	v.validateApprovals()
	v.validateGates()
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
		if item.Status == state.WorkDone {
			if len(item.Evidence) == 0 {
				v.addWorkFinding("work.done_evidence_missing", item.ID, fmt.Sprintf("work item %q is done but has no evidence", item.ID))
			}
			for _, gate := range item.Gates {
				if !hasPassingGate(v.state.Gates, item.ID, gate) {
					v.addWorkFinding("work.done_gate_missing", item.ID, fmt.Sprintf("work item %q is done but required gate %q has no passing run", item.ID, gate))
				}
			}
		}
	}
	return ids
}

func (v *validator) validateWorkReferences() {
	done := doneWork(v.state.Work)
	for _, item := range v.state.Work {
		for _, dep := range item.DependsOn {
			if !v.workIDs[dep] {
				v.addWorkFinding("work.dependency_unknown", item.ID, fmt.Sprintf("work item %q depends on unknown work item %q", item.ID, dep))
				continue
			}
			if statusRequiresDoneDependencies(item.Status) && !done[dep] {
				v.addWorkFinding("work.dependency_incomplete", item.ID, fmt.Sprintf("work item %q is %q but dependency %q is not done", item.ID, item.Status, dep))
			}
		}
		for _, blocker := range item.BlockedBy {
			v.validateBlocker(item, blocker)
		}
		if statusRequiresDoneDependencies(item.Status) && v.hasUnresolvedBlocker(item, done) {
			v.addWorkFinding("work.blocker_unresolved_executable", item.ID, fmt.Sprintf("work item %q is %q but has unresolved blockers", item.ID, item.Status))
		}
	}
}

func (v *validator) validateQuestions() {
	for _, question := range v.state.Questions {
		if question.WorkID != "" && !v.workIDs[question.WorkID] {
			v.addTargetFinding("question.work_unknown", question.ID, fmt.Sprintf("question %q references unknown work item %q", question.ID, question.WorkID))
		}
	}
}

func (v *validator) validateBlocker(item state.WorkItem, blocker string) {
	switch {
	case strings.HasPrefix(blocker, "question:"):
		id := strings.TrimPrefix(blocker, "question:")
		question, ok := v.questions[id]
		if !ok {
			v.addWorkFinding("work.blocker_question_unknown", item.ID, fmt.Sprintf("work item %q is blocked by unknown question %q", item.ID, id))
			return
		}
		if question.Status == "answered" {
			v.addWorkFinding("work.blocker_question_resolved", item.ID, fmt.Sprintf("work item %q is blocked by resolved question %q", item.ID, id))
			return
		}
		if question.WorkID != "" && question.WorkID != item.ID {
			v.addWorkFinding("work.blocker_question_mismatch", item.ID, fmt.Sprintf("work item %q is blocked by question %q for work item %q", item.ID, id, question.WorkID))
		}
	case strings.HasPrefix(blocker, "approval:"):
		id := strings.TrimPrefix(blocker, "approval:")
		approval, ok := v.approvals[id]
		if !ok {
			v.addWorkFinding("work.blocker_approval_unknown", item.ID, fmt.Sprintf("work item %q is blocked by unknown approval %q", item.ID, id))
			return
		}
		if approval.Status != "pending" {
			v.addWorkFinding("work.blocker_approval_resolved", item.ID, fmt.Sprintf("work item %q is blocked by non-pending approval %q", item.ID, id))
		}
	default:
		if v.workIDs[blocker] {
			return
		}
		if question, ok := v.questions[blocker]; ok {
			if question.Status == "answered" {
				v.addWorkFinding("work.blocker_question_resolved", item.ID, fmt.Sprintf("work item %q is blocked by resolved question %q", item.ID, blocker))
				return
			}
			if question.WorkID != "" && question.WorkID != item.ID {
				v.addWorkFinding("work.blocker_question_mismatch", item.ID, fmt.Sprintf("work item %q is blocked by question %q for work item %q", item.ID, blocker, question.WorkID))
			}
			return
		}
		if approval, ok := v.approvals[blocker]; ok {
			if approval.Status != "pending" {
				v.addWorkFinding("work.blocker_approval_resolved", item.ID, fmt.Sprintf("work item %q is blocked by non-pending approval %q", item.ID, blocker))
			}
			return
		}
		v.addWorkFinding("work.blocker_unknown", item.ID, fmt.Sprintf("work item %q is blocked by unknown work item %q", item.ID, blocker))
	}
}

func (v *validator) hasUnresolvedBlocker(item state.WorkItem, done map[string]bool) bool {
	for _, blocker := range item.BlockedBy {
		if v.blockerUnresolved(blocker, done) {
			return true
		}
	}
	return false
}

func (v *validator) blockerUnresolved(blocker string, done map[string]bool) bool {
	if strings.HasPrefix(blocker, "question:") {
		question, ok := v.questions[strings.TrimPrefix(blocker, "question:")]
		return ok && question.Status != "answered"
	}
	if strings.HasPrefix(blocker, "approval:") {
		approval, ok := v.approvals[strings.TrimPrefix(blocker, "approval:")]
		return ok && approval.Status == "pending"
	}
	if question, ok := v.questions[blocker]; ok {
		return question.Status != "answered"
	}
	if approval, ok := v.approvals[blocker]; ok {
		return approval.Status == "pending"
	}
	if v.workIDs[blocker] {
		return !done[blocker]
	}
	return false
}

func (v *validator) validateIntakePaths() {
	if !isRepoLocalPath(v.state.Intake.ScopePath) {
		v.addTargetFinding("intake.scope_path_invalid", "", fmt.Sprintf("intake scope path %q is not repo-local", v.state.Intake.ScopePath))
	}
	if !isRepoLocalPath(v.state.Intake.PlanPath) {
		v.addTargetFinding("intake.plan_path_invalid", "", fmt.Sprintf("intake plan path %q is not repo-local", v.state.Intake.PlanPath))
	}
}

func (v *validator) validateApprovals() {
	ids := map[string]bool{}
	for _, approval := range v.state.Approvals {
		if approval.ID != "" {
			if ids[approval.ID] {
				v.addTargetFinding("approval.id_duplicate", approval.ID, fmt.Sprintf("approval id %q is duplicated", approval.ID))
			}
			ids[approval.ID] = true
		}
		if !isRepoLocalPath(approval.Artifact) {
			v.addTargetFinding("approval.artifact_path_invalid", approval.ID, fmt.Sprintf("approval %q artifact path %q is not repo-local", approval.ID, approval.Artifact))
		}
	}
}

func (v *validator) validateGates() {
	for _, gate := range v.state.Gates {
		if gate.WorkID != "" && !v.workIDs[gate.WorkID] {
			v.addTargetFinding("gate.work_unknown", gate.ID, fmt.Sprintf("gate run %q references unknown work item %q", gate.ID, gate.WorkID))
		}
		if !isRepoLocalPath(gate.OutputPath) {
			v.addTargetFinding("gate.output_path_invalid", gate.ID, fmt.Sprintf("gate run %q output path %q is not repo-local", gate.ID, gate.OutputPath))
		}
	}
}

func (v *validator) validateAllowedWriteConflicts() {
	owners := map[string]string{}
	for _, item := range sortedWork(v.state.Work) {
		if !activeWork(item.Status) || len(item.AllowedWriteSet) == 0 {
			continue
		}
		for _, path := range sortedStrings(item.AllowedWriteSet) {
			if !isRepoLocalPath(path) {
				continue
			}
			canonical := canonicalRepoPath(path)
			conflicted := false
			for existing, owner := range owners {
				if owner == item.ID || !pathsOverlap(existing, canonical) {
					continue
				}
				v.addWorkFinding("work.allowed_write_conflict", owner, fmt.Sprintf("work item %q and work item %q both allow writes under %q and %q", owner, item.ID, existing, canonical))
				v.addWorkFinding("work.allowed_write_conflict", item.ID, fmt.Sprintf("work item %q and work item %q both allow writes under %q and %q", owner, item.ID, existing, canonical))
				conflicted = true
				break
			}
			if !conflicted {
				owners[canonical] = item.ID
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
			if !isRepoLocalPath(path) {
				v.addWorkFinding("work.context_path_invalid", item.ID, fmt.Sprintf("work item %q context path %q is not repo-local", item.ID, path))
				continue
			}
			if !pathExists(v.root, path) {
				v.addWorkFinding("work.context_missing", item.ID, fmt.Sprintf("work item %q references missing context file %q", item.ID, path))
			}
		}
		for _, path := range item.TargetFiles {
			if !isRepoLocalPath(path) {
				v.addWorkFinding("work.target_path_invalid", item.ID, fmt.Sprintf("work item %q target path %q is not repo-local", item.ID, path))
				continue
			}
			parent := filepath.Dir(path)
			if parent == "." || parent == "" {
				continue
			}
			if !dirExists(v.root, parent) {
				v.addWorkFinding("work.target_parent_missing", item.ID, fmt.Sprintf("work item %q targets %q but parent directory %q does not exist", item.ID, path, parent))
			}
		}
		for _, path := range item.TestFiles {
			if !isRepoLocalPath(path) {
				v.addWorkFinding("work.test_path_invalid", item.ID, fmt.Sprintf("work item %q test path %q is not repo-local", item.ID, path))
			}
		}
		for _, path := range item.AllowedWriteSet {
			if !isRepoLocalPath(path) {
				v.addWorkFinding("work.allowed_write_path_invalid", item.ID, fmt.Sprintf("work item %q allowed write path %q is not repo-local", item.ID, path))
			}
		}
		for _, evidence := range item.Evidence {
			if !isRepoLocalPath(evidence.Path) {
				v.addWorkFinding("work.evidence_path_invalid", item.ID, fmt.Sprintf("work item %q evidence path %q is not repo-local", item.ID, evidence.Path))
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
		for _, example := range contract.Examples {
			if isPathLike(example) && !isRepoLocalPath(example) {
				v.addTargetFinding("contract.example_path_invalid", contract.ID, fmt.Sprintf("contract %q example path %q is not repo-local", contract.ID, example))
			}
		}
		if isPathLike(contract.Verification) && !isRepoLocalPath(contract.Verification) {
			v.addTargetFinding("contract.verification_path_invalid", contract.ID, fmt.Sprintf("contract %q verification path %q is not repo-local", contract.ID, contract.Verification))
		}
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
	if v.state.Intake.ScopePath != "" && !hasApprovedApprovalType(v.state.Approvals, "scope_approval") {
		v.addTargetFinding("approval.scope_missing", "", fmt.Sprintf("scope artifact %q requires an approved scope_approval approval", v.state.Intake.ScopePath))
	}
	if v.state.Intake.PlanPath != "" && !hasApprovedApprovalType(v.state.Approvals, "plan_approval") {
		v.addTargetFinding("approval.plan_missing", "", fmt.Sprintf("plan artifact %q requires an approved plan_approval approval", v.state.Intake.PlanPath))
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

func hasApprovedApprovalType(approvals []state.Approval, approvalType string) bool {
	for _, approval := range approvals {
		if approval.Type == approvalType && approval.Status == "answered" && approval.Answer == "approve" {
			return true
		}
	}
	return false
}

func questionsByID(questions []state.Question) map[string]state.Question {
	byID := make(map[string]state.Question, len(questions))
	for _, question := range questions {
		if question.ID != "" {
			byID[question.ID] = question
		}
	}
	return byID
}

func approvalsByID(approvals []state.Approval) map[string]state.Approval {
	byID := make(map[string]state.Approval, len(approvals))
	for _, approval := range approvals {
		if approval.ID != "" {
			byID[approval.ID] = approval
		}
	}
	return byID
}

func isRepoLocalPath(path string) bool {
	if path == "" || filepath.IsAbs(path) {
		return path == ""
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func canonicalRepoPath(path string) string {
	return filepath.ToSlash(filepath.Clean(path))
}

func pathsOverlap(a string, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func isPathLike(value string) bool {
	if value == "" {
		return false
	}
	return filepath.IsAbs(value) || strings.HasPrefix(value, ".") || strings.ContainsAny(value, `/\`)
}

func activeWork(status state.WorkStatus) bool {
	return status != state.WorkDone && status != state.WorkFailed && status != state.WorkAbandoned
}

func statusRequiresDoneDependencies(status state.WorkStatus) bool {
	switch status {
	case state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview:
		return true
	default:
		return false
	}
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

func sortedWork(items []state.WorkItem) []state.WorkItem {
	sorted := append([]state.WorkItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ID < sorted[j].ID
	})
	return sorted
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
