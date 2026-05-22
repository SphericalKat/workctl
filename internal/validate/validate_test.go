package validate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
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
