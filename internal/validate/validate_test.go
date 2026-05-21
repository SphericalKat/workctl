package validate

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestValidateRequiresIntegrationCoverageForProviderConsumerContract(t *testing.T) {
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
	if result.Valid {
		t.Fatalf("Run() Valid = true, want false")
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
	if !result.Valid {
		t.Fatalf("Run() Valid = false, want true: %+v", result.Findings)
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
		if finding.Code == code && finding.Target == target {
			return true
		}
	}
	return false
}
