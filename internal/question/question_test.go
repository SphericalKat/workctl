package question

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestQuestionCreateBlocksWorkItem(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work = append(st.Work, state.WorkItem{
		ID:     "w1",
		Status: state.WorkReady,
	})
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	if err := Create(root, state.Question{ID: "q1", WorkID: "w1", Prompt: "Which path?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	st, err = s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Questions) != 1 {
		t.Fatalf("Questions length = %d, want 1", len(st.Questions))
	}
	if st.Questions[0].Status != "pending" {
		t.Fatalf("Question.Status = %q, want %q", st.Questions[0].Status, "pending")
	}
	if st.Work[0].Status != state.WorkBlockedOnQuestion {
		t.Fatalf("Work.Status = %q, want %q", st.Work[0].Status, state.WorkBlockedOnQuestion)
	}
	if len(st.Work[0].BlockedBy) != 1 || st.Work[0].BlockedBy[0] != "question:q1" {
		t.Fatalf("Work.BlockedBy = %+v, want [question:q1]", st.Work[0].BlockedBy)
	}
}

func TestQuestionCreateRejectsUnknownWorkID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if err := Create(root, state.Question{ID: "q1", WorkID: "missing", Prompt: "Which path?", Kind: "clarification"}); err == nil {
		t.Fatal("Create() error = nil, want unknown work error")
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Questions) != 0 {
		t.Fatalf("Questions length = %d, want 0", len(st.Questions))
	}
}

func TestQuestionCreateRejectsTerminalWorkID(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkDone, state.WorkFailed, state.WorkAbandoned} {
		t.Run(string(status), func(t *testing.T) {
			root := testutil.TempRepo(t)
			if err := initx.Run(root, initx.Options{}); err != nil {
				t.Fatalf("init: %v", err)
			}
			s := store.New(root)
			st, err := s.LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			st.Work = append(st.Work, state.WorkItem{ID: "w1", Status: status})
			if err := s.SaveState(st); err != nil {
				t.Fatalf("SaveState() error = %v", err)
			}

			err = Create(root, state.Question{ID: "q1", WorkID: "w1", Prompt: "Which path?", Kind: "clarification"})

			if err == nil {
				t.Fatal("Create() error = nil, want terminal work error")
			}
			st, err = s.LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if len(st.Questions) != 0 {
				t.Fatalf("Questions length = %d, want 0", len(st.Questions))
			}
			if st.Work[0].Status != status {
				t.Fatalf("Work.Status = %q, want unchanged %q", st.Work[0].Status, status)
			}
		})
	}
}

func TestQuestionCreateAllocatesNextID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Question{ID: "q-2", Prompt: "Existing?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() existing error = %v", err)
	}

	if err := Create(root, state.Question{Prompt: "Next?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() generated error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if got := st.Questions[1].ID; got != "q-3" {
		t.Fatalf("generated question ID = %q, want %q", got, "q-3")
	}
}

func TestQuestionCreateRejectsDuplicateID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Question{ID: "q-1", Prompt: "First?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() first error = %v", err)
	}

	if err := Create(root, state.Question{ID: "q-1", Prompt: "Duplicate?", Kind: "clarification"}); err == nil {
		t.Fatal("Create() duplicate error = nil, want error")
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Questions) != 1 {
		t.Fatalf("Questions length = %d, want 1", len(st.Questions))
	}
}

func TestQuestionAnswerRecordsDecision(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Question{ID: "q1", Prompt: "Which path?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := Answer(root, "q1", "Use repo-local state"); err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Questions[0].Status != "answered" {
		t.Fatalf("Question.Status = %q, want %q", st.Questions[0].Status, "answered")
	}
	if st.Questions[0].Answer != "Use repo-local state" {
		t.Fatalf("Question.Answer = %q, want %q", st.Questions[0].Answer, "Use repo-local state")
	}
	if len(st.Decisions) != 1 {
		t.Fatalf("Decisions length = %d, want 1", len(st.Decisions))
	}
	if st.Decisions[0].QuestionID != "q1" {
		t.Fatalf("Decision.QuestionID = %q, want %q", st.Decisions[0].QuestionID, "q1")
	}
}

func TestQuestionAnswerRejectsAlreadyAnsweredQuestion(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Question{ID: "q1", Prompt: "Which path?", Kind: "clarification"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := Answer(root, "q1", "Use repo-local state"); err != nil {
		t.Fatalf("Answer() first error = %v", err)
	}

	if err := Answer(root, "q1", "Use shared state"); err == nil {
		t.Fatal("Answer() second error = nil, want error")
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Questions[0].Answer != "Use repo-local state" {
		t.Fatalf("Question.Answer = %q, want %q", st.Questions[0].Answer, "Use repo-local state")
	}
	if len(st.Decisions) != 1 {
		t.Fatalf("Decisions length = %d, want 1", len(st.Decisions))
	}
	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	answeredEvents := 0
	for _, event := range events {
		if event.Type == "question.answered" {
			answeredEvents++
		}
	}
	if answeredEvents != 1 {
		t.Fatalf("question.answered events = %d, want 1", answeredEvents)
	}
}

func TestQuestionAnswerRejectsAnswerOutsideOptions(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Create(root, state.Question{ID: "q1", Prompt: "Which path?", Kind: "clarification", Options: []string{"left", "right"}}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := Answer(root, "q1", "middle")

	if err == nil {
		t.Fatal("Answer() error = nil, want invalid option error")
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Questions[0].Status != "pending" {
		t.Fatalf("Question.Status = %q, want pending", st.Questions[0].Status)
	}
	if st.Questions[0].Answer != "" {
		t.Fatalf("Question.Answer = %q, want empty", st.Questions[0].Answer)
	}
}
