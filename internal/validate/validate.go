package validate

import (
	"fmt"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Finding struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

type Result struct {
	Valid    bool      `json:"valid"`
	Findings []Finding `json:"findings"`
}

func Run(root string) (Result, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return Result{}, err
	}

	var findings []Finding
	for _, contract := range st.Contracts {
		if contract.Provider == "" || len(contract.Consumers) == 0 {
			continue
		}
		if hasIntegrationCoverage(st.Work, contract.ID) {
			continue
		}
		findings = append(findings, Finding{
			Code:    "contract.integration_missing",
			Target:  contract.ID,
			Message: fmt.Sprintf("contract %q has provider and consumers but no integration work item consumes it", contract.ID),
		})
	}

	return Result{Valid: len(findings) == 0, Findings: findings}, nil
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
