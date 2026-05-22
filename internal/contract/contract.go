package contract

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

func Create(root string, c state.Contract) error {
	if c.ID == "" {
		return fmt.Errorf("contract id is required")
	}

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
	if findContract(st.Contracts, c.ID) >= 0 {
		return fmt.Errorf("contract %q already exists", c.ID)
	}
	st.Contracts = append(st.Contracts, c)

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        fmt.Sprintf("evt-contract.created-%s-%d", c.ID, time.Now().UTC().UnixNano()),
		Type:      "contract.created",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"contract_id": c.ID,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func List(root string) ([]state.Contract, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	return st.Contracts, nil
}

func Impact(root string, contractID string) ([]state.WorkItem, error) {
	if contractID == "" {
		return nil, fmt.Errorf("contract id is required")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	if findContract(st.Contracts, contractID) < 0 {
		return nil, fmt.Errorf("contract %q not found", contractID)
	}
	return impactedWork(st.Work, contractID), nil
}

func MarkChanged(root string, contractID string, summary string) error {
	if contractID == "" {
		return fmt.Errorf("contract id is required")
	}
	if summary == "" {
		return fmt.Errorf("summary is required")
	}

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
	if findContract(st.Contracts, contractID) < 0 {
		return fmt.Errorf("contract %q not found", contractID)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	changeEventID := fmt.Sprintf("evt-contract.changed-%s-%d", contractID, time.Now().UTC().UnixNano())
	if err := s.AppendEvent(state.Event{
		ID:        changeEventID,
		Type:      "contract.changed",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"contract_id": contractID,
			"summary":     summary,
		},
	}); err != nil {
		return err
	}

	for _, item := range impactedWork(st.Work, contractID) {
		if err := s.AppendEvent(state.Event{
			ID:        fmt.Sprintf("evt-contract.impacted-%s-%s-%d", contractID, item.ID, time.Now().UTC().UnixNano()),
			Type:      "contract.impacted",
			Actor:     "workctl",
			WorkID:    item.ID,
			CreatedAt: now,
			Payload: map[string]any{
				"change_event_id": changeEventID,
				"contract_id":     contractID,
				"summary":         summary,
				"work_id":         item.ID,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func impactedWork(items []state.WorkItem, contractID string) []state.WorkItem {
	var impacted []state.WorkItem
	for _, item := range items {
		for _, consumed := range item.Consumes {
			if consumed == contractID {
				impacted = append(impacted, item)
				break
			}
		}
	}
	return impacted
}

func findContract(contracts []state.Contract, id string) int {
	for i := range contracts {
		if contracts[i].ID == id {
			return i
		}
	}
	return -1
}
