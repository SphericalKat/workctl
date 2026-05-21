package decision

import (
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Input struct {
	ID         string
	QuestionID string
	Summary    string
}

func Record(root string, in Input) error {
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

	now := time.Now().UTC().Format(time.RFC3339)
	st.Decisions = append(st.Decisions, state.Decision{
		ID:         in.ID,
		QuestionID: in.QuestionID,
		Summary:    in.Summary,
		RecordedAt: now,
	})
	if err := s.SaveState(st); err != nil {
		return err
	}
	return s.AppendEvent(state.Event{
		ID:        "evt-" + in.ID,
		Type:      "decision.recorded",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"decision_id": in.ID,
			"summary":     in.Summary,
		},
	})
}
