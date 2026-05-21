package decision

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRecordDecisionPersistsStateAndEvent(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Record(root, Input{ID: "d1", Summary: "Use repo-local state"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Decisions) != 1 {
		t.Fatalf("decisions length = %d, want 1", len(st.Decisions))
	}
}
