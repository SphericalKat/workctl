package validate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/question"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestValidatePassesInitializedEmptyState(t *testing.T) {
	root := initializedRepo(t)

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.OK {
		t.Fatalf("Run() OK = false, want true: %+v", result.Findings)
	}
	if len(result.Findings) != 0 {
		t.Fatalf("Findings length = %d, want 0: %+v", len(result.Findings), result.Findings)
	}
}

func TestValidateFailsUnknownWorkDependency(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implementation", DependsOn: []string{"W404"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.dependency_unknown", "W001") {
		t.Fatalf("Findings missing unknown dependency error: %+v", result.Findings)
	}
}

func TestValidateFailsInvalidWorkKindAndRole(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkKind("invalid-kind"), Role: state.RoleWorker, Status: state.WorkPending, Title: "Invalid kind"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.Role("invalid-role"), Status: state.WorkPending, Title: "Invalid role"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.kind_invalid", "W001") {
		t.Fatalf("Findings missing invalid kind error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.role_invalid", "W002") {
		t.Fatalf("Findings missing invalid role error: %+v", result.Findings)
	}
}

func TestValidateFailsExecutableWorkWithIncompleteDependencies(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Dependent", DependsOn: []string{"W000"}},
				}
			})

			result, err := Run(root)

			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if result.OK {
				t.Fatal("Run() OK = true, want false")
			}
			if !hasFinding(result.Findings, "work.dependency_incomplete", "W001") {
				t.Fatalf("Findings missing incomplete dependency error: %+v", result.Findings)
			}
		})
	}
}

func TestValidateFailsExecutableWorkWithUnresolvedBlockers(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkReady, state.WorkClaimed, state.WorkPlanning, state.WorkImplementing, state.WorkVerifying, state.WorkNeedsReview} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeState(t, root, func(st *state.State) {
				st.Questions = []state.Question{
					{ID: "q-1", WorkID: "W001", Status: "pending"},
				}
				st.Approvals = []state.Approval{
					{ID: "a-1", Type: "plan_approval", Status: "pending"},
				}
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Question blocked", BlockedBy: []string{"question:q-1"}},
					{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Approval blocked", BlockedBy: []string{"approval:a-1"}},
				}
			})

			result, err := Run(root)

			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if result.OK {
				t.Fatal("Run() OK = true, want false")
			}
			if !hasFinding(result.Findings, "work.blocker_unresolved_executable", "W001") {
				t.Fatalf("Findings missing unresolved question blocker: %+v", result.Findings)
			}
			if !hasFinding(result.Findings, "work.blocker_unresolved_executable", "W002") {
				t.Fatalf("Findings missing unresolved approval blocker: %+v", result.Findings)
			}
		})
	}
}

func TestValidateFailsDoneWorkWithIncompleteDependenciesOrUnresolvedBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W002", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependency"},
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Dependent done", DependsOn: []string{"W000"}, Evidence: []state.Evidence{{Type: "note", Summary: "Evidence"}}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Blocked done", BlockedBy: []string{"question:q-1"}, Evidence: []state.Evidence{{Type: "note", Summary: "Evidence"}}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.dependency_incomplete", "W001") {
		t.Fatalf("Findings missing done incomplete dependency error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.blocker_unresolved_executable", "W002") {
		t.Fatalf("Findings missing done unresolved blocker error: %+v", result.Findings)
	}
}

func TestValidateFailsQuestionWithUnknownWorkID(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W404", Status: "pending", Prompt: "Which path?"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "question.work_unknown", "q-1") {
		t.Fatalf("Findings missing unknown question work error: %+v", result.Findings)
	}
}

func TestValidatePassesQuestionBlockedWorkAfterQuestionCreate(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Needs answer"},
		}
	})
	if err := question.Create(root, state.Question{ID: "q-1", WorkID: "W001", Prompt: "Which path?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.OK {
		t.Fatalf("Run() OK = false, want true: %+v", result.Findings)
	}
}

func TestValidateChecksStructuredBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Question", BlockedBy: []string{"question:q-missing"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Approval", BlockedBy: []string{"approval:a-missing"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.blocker_question_unknown", "W001") {
		t.Fatalf("Findings missing unknown question blocker: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.blocker_approval_unknown", "W002") {
		t.Fatalf("Findings missing unknown approval blocker: %+v", result.Findings)
	}
}

func TestValidateAcceptsLegacyBareQuestionAndApprovalBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "plan_approval", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Question", BlockedBy: []string{"q-1"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Approval", BlockedBy: []string{"approval-1"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !result.OK {
		t.Fatalf("Run() OK = false, want true: %+v", result.Findings)
	}
}

func TestValidateChecksLegacyBareQuestionAndApprovalBlockers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "answered"},
			{ID: "q-2", WorkID: "W404", Status: "pending"},
		}
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "plan_approval", Status: "answered", Answer: "approve"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Resolved question", BlockedBy: []string{"q-1"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Mismatched question", BlockedBy: []string{"q-2"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Resolved approval", BlockedBy: []string{"approval-1"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	for _, tt := range []struct {
		code string
		id   string
	}{
		{code: "work.blocker_question_resolved", id: "W001"},
		{code: "work.blocker_question_mismatch", id: "W002"},
		{code: "work.blocker_approval_resolved", id: "W003"},
	} {
		if !hasFinding(result.Findings, tt.code, tt.id) {
			t.Fatalf("Findings missing %s/%s: %+v", tt.code, tt.id, result.Findings)
		}
	}
}

func TestValidateFailsGateRunWithUnknownWorkID(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W404", Command: "go test ./...", OutputPath: ".workctl/logs/gate.log", Status: "passed"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "gate.work_unknown", "gate-1") {
		t.Fatalf("Findings missing unknown gate work error: %+v", result.Findings)
	}
}

func TestValidateFailsWorkCycle(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "One", DependsOn: []string{"W002"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Two", DependsOn: []string{"W001"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.dependency_cycle", "W001") && !hasFinding(result.Findings, "work.dependency_cycle", "W002") {
		t.Fatalf("Findings missing cycle error: %+v", result.Findings)
	}
}

func TestValidateRejectsAbsoluteAndEscapingStatePaths(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Intake.ScopePath = "/tmp/scope.md"
		st.Intake.PlanPath = "../plan.md"
		st.Work = []state.WorkItem{
			{
				ID:              "W001",
				Kind:            state.WorkImplementation,
				Role:            state.RoleWorker,
				Status:          state.WorkReady,
				Title:           "Implementation",
				ContextFiles:    []string{"/tmp/context.md"},
				TargetFiles:     []string{"../target.go"},
				TestFiles:       []string{"tests/../outside/../../bad_test.go"},
				AllowedWriteSet: []string{"/tmp/write.go"},
				Evidence:        []state.Evidence{{Type: "test", Path: "../evidence.log"}},
			},
		}
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "scope_approval", Status: "pending", Artifact: "/tmp/approval.md"},
			{ID: "approval-2", Type: "plan_approval", Status: "pending", Artifact: "../approval.md"},
		}
		st.Contracts = []state.Contract{
			{ID: "contract-1", Examples: []string{"/tmp/example.json"}, Verification: "../verify.md"},
		}
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W001", OutputPath: "/tmp/gate.log", Status: "passed"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for _, tt := range []struct {
		code   string
		target string
	}{
		{code: "intake.scope_path_invalid", target: ""},
		{code: "intake.plan_path_invalid", target: ""},
		{code: "work.context_path_invalid", target: "W001"},
		{code: "work.target_path_invalid", target: "W001"},
		{code: "work.test_path_invalid", target: "W001"},
		{code: "work.allowed_write_path_invalid", target: "W001"},
		{code: "work.evidence_path_invalid", target: "W001"},
		{code: "approval.artifact_path_invalid", target: "approval-1"},
		{code: "approval.artifact_path_invalid", target: "approval-2"},
		{code: "contract.example_path_invalid", target: "contract-1"},
		{code: "contract.verification_path_invalid", target: "contract-1"},
		{code: "gate.output_path_invalid", target: "gate-1"},
	} {
		if !hasFinding(result.Findings, tt.code, tt.target) {
			t.Fatalf("Findings missing %s/%s: %+v", tt.code, tt.target, result.Findings)
		}
	}
}

func TestValidateFailsOverlappingAllowedWriteSets(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "One", AllowedWriteSet: []string{"internal/foo.go", "internal/one.go"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkClaimed, Title: "Two", AllowedWriteSet: []string{"internal/foo.go", "internal/two.go"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Done", AllowedWriteSet: []string{"internal/foo.go"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.allowed_write_conflict", "W001") {
		t.Fatalf("Findings missing allowed write conflict: %+v", result.Findings)
	}
}

func TestValidateFailsContainedAllowedWriteSets(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Directory", AllowedWriteSet: []string{"internal"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkClaimed, Title: "File", AllowedWriteSet: []string{"internal/work/work.go"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.allowed_write_conflict", "W001") {
		t.Fatalf("Findings missing allowed write conflict for W001: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.allowed_write_conflict", "W002") {
		t.Fatalf("Findings missing allowed write conflict for W002: %+v", result.Findings)
	}
}

func TestValidateFailsMissingContextFile(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implementation", ContextFiles: []string{"docs/missing.md"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.context_missing", "W001") {
		t.Fatalf("Findings missing context file error: %+v", result.Findings)
	}
}

func TestValidateFailsTargetParentIsRegularFile(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implementation", TargetFiles: []string{"not-dir/output.go"}},
		}
	})
	if err := os.WriteFile(filepath.Join(root, "not-dir"), []byte("file"), 0644); err != nil {
		t.Fatalf("write parent file: %v", err)
	}

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.target_parent_missing", "W001") {
		t.Fatalf("Findings missing target parent file error: %+v", result.Findings)
	}
}

func TestValidateFailsMissingIntegrationCoverage(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W001", Consumers: []string{"W002"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Provider"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "contract.integration_missing", "api:v1") {
		t.Fatalf("Findings missing integration coverage error: %+v", result.Findings)
	}

	writeState(t, root, func(st *state.State) {
		st.Work = append(st.Work, state.WorkItem{
			ID:       "W003",
			Kind:     state.WorkIntegration,
			Role:     state.RoleWorker,
			Status:   state.WorkReady,
			Title:    "Integration coverage",
			Consumes: []string{"api:v1"},
		})
	})

	result, err = Run(root)

	if err != nil {
		t.Fatalf("Run() with integration error = %v", err)
	}
	if !result.OK {
		t.Fatalf("Run() OK = false, want true: %+v", result.Findings)
	}
}

func TestValidateFailsUnknownContractProvider(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W404", Consumers: []string{"W001"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer"},
			{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Integration coverage", Consumes: []string{"api:v1"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "contract.provider_unknown", "api:v1") {
		t.Fatalf("Findings missing unknown provider error: %+v", result.Findings)
	}
}

func TestValidateFailsUnknownContractConsumerWithIntegrationCoverage(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W001", Consumers: []string{"W404"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Provider"},
			{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Integration coverage", Consumes: []string{"api:v1"}},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "contract.consumer_unknown", "api:v1") {
		t.Fatalf("Findings missing unknown consumer error: %+v", result.Findings)
	}
}

func TestValidateFailsInvalidTransitionRecordedInState(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkStatus("not_a_status"), Title: "Impossible state"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked without blocker"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.status_invalid", "W001") {
		t.Fatalf("Findings missing invalid status error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.blocker_missing", "W002") {
		t.Fatalf("Findings missing impossible blocker state error: %+v", result.Findings)
	}
}

func TestValidateFailsDoneWorkWithoutEvidenceOrRequiredGate(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "No evidence"},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Missing gate", Gates: []string{"go test ./internal/work"}, Evidence: []state.Evidence{{Type: "test", Summary: "Ran tests"}}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Complete", Gates: []string{"go test ./internal/cli"}, Evidence: []state.Evidence{{Type: "test", Summary: "Ran CLI tests"}}},
		}
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W002", Command: "go test ./internal/work", Status: "failed", ExitCode: 1},
			{ID: "gate-2", WorkID: "W003", Command: "go test ./internal/cli", Status: "passed", ExitCode: 0},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatalf("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.done_evidence_missing", "W001") {
		t.Fatalf("Findings missing done evidence error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "work.done_gate_missing", "W002") {
		t.Fatalf("Findings missing done gate error: %+v", result.Findings)
	}
	if hasFinding(result.Findings, "work.done_evidence_missing", "W003") || hasFinding(result.Findings, "work.done_gate_missing", "W003") {
		t.Fatalf("Findings unexpectedly flagged valid done work: %+v", result.Findings)
	}
}

func TestValidateFailsDoneWorkWhenLatestRequiredGateFailed(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkDone, Title: "Latest gate failed", Gates: []string{"go test ./..."}, Evidence: []state.Evidence{{Type: "test", Summary: "Ran tests"}}},
		}
		st.Gates = []state.GateRun{
			{ID: "gate-1", WorkID: "W001", Command: "go test ./...", Status: "passed", ExitCode: 0, FinishedAt: "2026-05-22T01:00:00Z"},
			{ID: "gate-2", WorkID: "W001", Command: "go test ./...", Status: "failed", ExitCode: 1, FinishedAt: "2026-05-22T02:00:00Z"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "work.done_gate_missing", "W001") {
		t.Fatalf("Findings missing latest failed gate error: %+v", result.Findings)
	}
}

func TestValidateChecksTargetParentsContractsAndApprovals(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Intake.ScopePath = ".workctl/artifacts/scope.md"
		st.Intake.PlanPath = ".workctl/artifacts/plan.md"
		st.Work = []state.WorkItem{
			{
				ID:          "W001",
				Kind:        state.WorkImplementation,
				Role:        state.RoleWorker,
				Status:      state.WorkReady,
				Title:       "Implementation",
				TargetFiles: []string{"missing-dir/output.go"},
				Consumes:    []string{"missing-contract"},
				Publishes:   []string{"published-contract"},
			},
		}
		st.Contracts = []state.Contract{
			{ID: "published-contract", Provider: "W001"},
			{ID: "published-contract", Provider: "W001"},
		}
	})
	if err := os.WriteFile(filepath.Join(root, ".workctl", "artifacts", "scope.md"), []byte("scope"), 0644); err != nil {
		t.Fatalf("write scope: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".workctl", "artifacts", "plan.md"), []byte("plan"), 0644); err != nil {
		t.Fatalf("write plan: %v", err)
	}

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for _, tt := range []struct {
		code string
		id   string
	}{
		{code: "work.target_parent_missing", id: "W001"},
		{code: "contract.reference_unknown", id: "W001"},
		{code: "contract.id_duplicate", id: "published-contract"},
		{code: "approval.scope_missing", id: ""},
		{code: "approval.plan_missing", id: ""},
	} {
		if !hasFinding(result.Findings, tt.code, tt.id) {
			t.Fatalf("Findings missing %s/%s: %+v", tt.code, tt.id, result.Findings)
		}
	}
}

func TestValidateRequiresPositiveAnsweredScopeAndPlanApprovals(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Intake.ScopePath = ".workctl/artifacts/scope.md"
		st.Intake.PlanPath = ".workctl/artifacts/plan.md"
		st.Approvals = []state.Approval{
			{ID: "scope-approval", Type: "scope_approval", Status: "pending"},
			{ID: "plan-approval", Type: "plan_approval", Status: "answered", Answer: "revise"},
		}
	})
	if err := os.WriteFile(filepath.Join(root, ".workctl", "artifacts", "scope.md"), []byte("scope"), 0644); err != nil {
		t.Fatalf("write scope: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".workctl", "artifacts", "plan.md"), []byte("plan"), 0644); err != nil {
		t.Fatalf("write plan: %v", err)
	}

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "approval.scope_missing", "") {
		t.Fatalf("Findings missing scope approval error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "approval.plan_missing", "") {
		t.Fatalf("Findings missing plan approval error: %+v", result.Findings)
	}

	writeState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "scope-approval", Type: "scope_approval", Status: "answered", Answer: "approve"},
			{ID: "plan-approval", Type: "plan_approval", Status: "answered", Answer: "approve"},
		}
	})

	result, err = Run(root)

	if err != nil {
		t.Fatalf("Run() approved error = %v", err)
	}
	if !result.OK {
		t.Fatalf("Run() OK = false, want true: %+v", result.Findings)
	}
}

func TestValidateFailsDuplicateApprovalIDs(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "scope_approval", Status: "pending"},
			{ID: "approval-1", Type: "plan_approval", Status: "pending"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "approval.id_duplicate", "approval-1") {
		t.Fatalf("Findings missing duplicate approval error: %+v", result.Findings)
	}
}

func TestValidateFailsDuplicateQuestionIDsAndInvalidAnsweredChoices(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", Status: "answered", Options: []string{"yes", "no"}, Answer: "maybe"},
			{ID: "q-1", Status: "pending"},
		}
		st.Approvals = []state.Approval{
			{ID: "approval-1", Type: "plan_approval", Status: "answered", Options: []string{"approve", "reject"}, Answer: "maybe"},
		}
	})

	result, err := Run(root)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OK {
		t.Fatal("Run() OK = true, want false")
	}
	if !hasFinding(result.Findings, "question.id_duplicate", "q-1") {
		t.Fatalf("Findings missing duplicate question error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "question.answer_invalid", "q-1") {
		t.Fatalf("Findings missing invalid question answer error: %+v", result.Findings)
	}
	if !hasFinding(result.Findings, "approval.answer_invalid", "approval-1") {
		t.Fatalf("Findings missing invalid approval answer error: %+v", result.Findings)
	}
}

func initializedRepo(t *testing.T) string {
	t.Helper()
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	return root
}

func writeState(t *testing.T, root string, mutate func(*state.State)) {
	t.Helper()
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	mutate(&st)
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
}

func hasFinding(findings []Finding, code string, target string) bool {
	for _, finding := range findings {
		if finding.Code != code {
			continue
		}
		if finding.WorkID == target || finding.Target == target {
			return true
		}
	}
	return false
}
