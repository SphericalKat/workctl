package contract

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestCreateContractPersistsContract(t *testing.T) {
	root := initializedRepo(t)

	err := Create(root, state.Contract{
		ID:       "api:v1",
		Provider: "W001",
		Summary:  "Public API v1",
	})

	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Contracts) != 1 {
		t.Fatalf("Contracts length = %d, want 1", len(st.Contracts))
	}
	if st.Contracts[0].ID != "api:v1" || st.Contracts[0].Provider != "W001" || st.Contracts[0].Summary != "Public API v1" {
		t.Fatalf("stored contract = %+v", st.Contracts[0])
	}
}

func TestImpactFindsConsumers(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W001", Consumers: []string{"W002"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Provider"},
			{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
			{ID: "W003", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Other", Consumes: []string{"other"}},
		}
	})

	items, err := Impact(root, "api:v1")

	if err != nil {
		t.Fatalf("Impact() error = %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("Impact() returned %d items, want 1: %+v", len(items), items)
	}
	if items[0].ID != "W002" {
		t.Fatalf("Impact()[0].ID = %q, want W002", items[0].ID)
	}
}

func TestContractChangeCreatesImpactedEvent(t *testing.T) {
	root := initializedRepo(t)
	writeState(t, root, func(st *state.State) {
		st.Contracts = []state.Contract{
			{ID: "api:v1", Provider: "W001", Consumers: []string{"W002"}},
		}
		st.Work = []state.WorkItem{
			{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
		}
	})

	err := MarkChanged(root, "api:v1", "Changed response shape")

	if err != nil {
		t.Fatalf("MarkChanged() error = %v", err)
	}
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !hasContractEvent(events, "contract.changed", "api:v1") {
		t.Fatal("expected contract.changed event for api:v1")
	}
	if !hasImpactedEvent(events, "api:v1", "W002") {
		t.Fatal("expected contract.impacted event for W002")
	}
	changeID := contractEventID(events, "contract.changed", "api:v1")
	impactChangeID := impactedChangeEventID(events, "api:v1", "W002")
	if impactChangeID != changeID {
		t.Fatalf("impacted change_event_id = %q, want %q", impactChangeID, changeID)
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

func hasContractEvent(events []state.Event, eventType string, contractID string) bool {
	for _, evt := range events {
		if evt.Type == eventType && evt.Payload["contract_id"] == contractID {
			return true
		}
	}
	return false
}

func hasImpactedEvent(events []state.Event, contractID string, workID string) bool {
	for _, evt := range events {
		if evt.Type == "contract.impacted" && evt.Payload["contract_id"] == contractID && evt.WorkID == workID {
			return true
		}
	}
	return false
}

func contractEventID(events []state.Event, eventType string, contractID string) string {
	for _, evt := range events {
		if evt.Type == eventType && evt.Payload["contract_id"] == contractID {
			return evt.ID
		}
	}
	return ""
}

func impactedChangeEventID(events []state.Event, contractID string, workID string) string {
	for _, evt := range events {
		if evt.Type == "contract.impacted" && evt.Payload["contract_id"] == contractID && evt.WorkID == workID {
			id, _ := evt.Payload["change_event_id"].(string)
			return id
		}
	}
	return ""
}
