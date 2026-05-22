package question

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sphericalkat/workctl/internal/lifecycle"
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

	workIndex := -1
	if q.WorkID != "" {
		workIndex = findWorkIndex(st.Work, q.WorkID)
		if workIndex < 0 {
			return fmt.Errorf("work item %q not found", q.WorkID)
		}
		if lifecycle.TerminalStatus(st.Work[workIndex].Status) {
			return fmt.Errorf("work item %q is %q and cannot be blocked by a question", q.WorkID, st.Work[workIndex].Status)
		}
	}
	if q.ID == "" {
		q.ID = nextQuestionID(st.Questions)
	} else if hasQuestionID(st.Questions, q.ID) {
		return fmt.Errorf("question %q already exists", q.ID)
	}
	q.Status = "pending"
	st.Questions = append(st.Questions, q)
	if workIndex >= 0 {
		st.Work[workIndex].Status = state.WorkBlockedOnQuestion
		st.Work[workIndex].BlockedBy = append(st.Work[workIndex].BlockedBy, "question:"+q.ID)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.AppendEvent(state.Event{
		ID:        "evt-question-created-" + q.ID,
		Type:      "question.created",
		Actor:     "workctl",
		WorkID:    q.WorkID,
		CreatedAt: now,
		Payload: map[string]any{
			"question_id": q.ID,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func findWorkIndex(items []state.WorkItem, id string) int {
	for i, item := range items {
		if item.ID == id {
			return i
		}
	}
	return -1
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
			if st.Questions[i].Status == "answered" {
				return fmt.Errorf("question %q already answered", id)
			}
			if len(st.Questions[i].Options) > 0 && !contains(st.Questions[i].Options, answer) {
				return fmt.Errorf("question %q answer %q is not one of its options", id, answer)
			}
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
	if err := s.AppendEvent(state.Event{
		ID:        "evt-decision-" + id,
		Type:      "decision.recorded",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"decision_id": "decision-" + id,
			"summary":     answer,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}

func hasQuestionID(questions []state.Question, id string) bool {
	for _, question := range questions {
		if question.ID == id {
			return true
		}
	}
	return false
}

func nextQuestionID(questions []state.Question) string {
	maxID := 0
	for _, question := range questions {
		if !strings.HasPrefix(question.ID, "q-") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(question.ID, "q-"))
		if err != nil {
			continue
		}
		if n > maxID {
			maxID = n
		}
	}
	return fmt.Sprintf("q-%d", maxID+1)
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
