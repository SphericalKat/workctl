package contextpack

import (
	"fmt"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

const recentEventLimit = 20

type Pack struct {
	Role         state.Role          `json:"role"`
	Work         *state.WorkItem     `json:"work,omitempty"`
	Contracts    []state.Contract    `json:"contracts"`
	Decisions    []state.Decision    `json:"decisions"`
	Events       []state.Event       `json:"events"`
	Dependencies []DependencySummary `json:"dependencies"`
	Prompt       string              `json:"prompt"`
}

type DependencySummary struct {
	ID     string           `json:"id"`
	Status state.WorkStatus `json:"status"`
	Title  string           `json:"title"`
}

func Build(root string, role state.Role, workID string) (Pack, error) {
	prompt, err := promptFor(role)
	if err != nil {
		return Pack{}, err
	}
	if role == state.RoleWorker && workID == "" {
		return Pack{}, fmt.Errorf("worker prompts require work")
	}

	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		return Pack{}, err
	}
	events, err := s.LoadEvents()
	if err != nil {
		return Pack{}, err
	}

	pack := Pack{
		Role:      role,
		Contracts: st.Contracts,
		Decisions: st.Decisions,
		Events:    recentEvents(events, "", nil),
		Prompt:    prompt,
	}
	if workID == "" {
		return pack, nil
	}

	item, ok := findWork(st.Work, workID)
	if !ok {
		return Pack{}, fmt.Errorf("work %q not found", workID)
	}
	pack.Work = &item
	pack.Contracts = relevantContracts(st.Contracts, item)
	pack.Events = recentEvents(events, workID, contractIDs(pack.Contracts))
	pack.Dependencies = dependencySummaries(st.Work, item.DependsOn)
	return pack, nil
}

func promptFor(role state.Role) (string, error) {
	switch role {
	case state.RoleCoordinator:
		return "You are the coordinator. You are the only role that talks to humans; all other agents must ask structured questions through workctl.", nil
	case state.RolePlanner:
		return "You are the planner. Create work plans and use workctl for decisions, questions, approvals, contracts, and work creation.", nil
	case state.RoleWorker:
		return "You are a worker. Use workctl to claim work, fetch context, record event entries, create question records, run gate commands, and submit evidence.", nil
	case state.RoleReviewer:
		return "You are a reviewer. Validate evidence and create follow-up work for contract drift instead of silently accepting it.", nil
	case state.RoleScout:
		return "You are a scout. Probe integration boundaries and create findings that can become structured work.", nil
	default:
		return "", fmt.Errorf("unknown role %q", role)
	}
}

func findWork(items []state.WorkItem, id string) (state.WorkItem, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return state.WorkItem{}, false
}

func relevantContracts(contracts []state.Contract, item state.WorkItem) []state.Contract {
	ids := map[string]bool{}
	for _, id := range item.Consumes {
		ids[id] = true
	}
	for _, id := range item.Publishes {
		ids[id] = true
	}

	var relevant []state.Contract
	for _, contract := range contracts {
		if ids[contract.ID] || contract.Provider == item.ID || contains(contract.Consumers, item.ID) {
			relevant = append(relevant, contract)
		}
	}
	return relevant
}

func dependencySummaries(items []state.WorkItem, dependsOn []string) []DependencySummary {
	ids := map[string]bool{}
	for _, id := range dependsOn {
		ids[id] = true
	}
	var dependencies []DependencySummary
	for _, item := range items {
		if ids[item.ID] {
			dependencies = append(dependencies, DependencySummary{
				ID:     item.ID,
				Status: item.Status,
				Title:  item.Title,
			})
		}
	}
	return dependencies
}

func contractIDs(contracts []state.Contract) map[string]bool {
	ids := map[string]bool{}
	for _, contract := range contracts {
		ids[contract.ID] = true
	}
	return ids
}

func recentEvents(events []state.Event, workID string, contractIDs map[string]bool) []state.Event {
	var filtered []state.Event
	for _, event := range events {
		if workID == "" || event.WorkID == workID || eventReferencesContract(event, contractIDs) {
			filtered = append(filtered, event)
		}
	}
	if len(filtered) <= recentEventLimit {
		return filtered
	}
	return filtered[len(filtered)-recentEventLimit:]
}

func eventReferencesContract(event state.Event, contractIDs map[string]bool) bool {
	if len(contractIDs) == 0 || event.Payload == nil {
		return false
	}
	contractID, _ := event.Payload["contract_id"].(string)
	return contractIDs[contractID]
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
