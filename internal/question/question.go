package question

import (
	"fmt"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

func Create(root string, q state.Question) error {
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

	if q.ID == "" {
		q.ID = generatedID("q")
	}
	q.Status = "pending"
	st.Questions = append(st.Questions, q)
	if q.WorkID != "" {
		for i := range st.Work {
			if st.Work[i].ID == q.WorkID {
				st.Work[i].Status = state.WorkBlockedOnQuestion
				st.Work[i].BlockedBy = append(st.Work[i].BlockedBy, q.ID)
				break
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.SaveState(st); err != nil {
		return err
	}
	return s.AppendEvent(state.Event{
		ID:        "evt-question-created-" + q.ID,
		Type:      "question.created",
		Actor:     "workctl",
		WorkID:    q.WorkID,
		CreatedAt: now,
		Payload: map[string]any{
			"question_id": q.ID,
		},
	})
}

func List(root string) ([]state.Question, error) {
	st, err := store.New(root).LoadState()
	if err != nil {
		return nil, err
	}
	return st.Questions, nil
}

func Answer(root string, id string, answer string) error {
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

	found := false
	for i := range st.Questions {
		if st.Questions[i].ID == id {
			st.Questions[i].Status = "answered"
			st.Questions[i].Answer = answer
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("question %q not found", id)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	st.Decisions = append(st.Decisions, state.Decision{
		ID:         "decision-" + id,
		QuestionID: id,
		Summary:    answer,
		RecordedAt: now,
	})
	if err := s.SaveState(st); err != nil {
		return err
	}
	if err := s.AppendEvent(state.Event{
		ID:        "evt-question-answered-" + id,
		Type:      "question.answered",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"question_id": id,
			"answer":      answer,
		},
	}); err != nil {
		return err
	}
	return s.AppendEvent(state.Event{
		ID:        "evt-decision-" + id,
		Type:      "decision.recorded",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"decision_id": "decision-" + id,
			"summary":     answer,
		},
	})
}

func generatedID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
}
