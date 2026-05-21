package initx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestInitCreatesWorkctlTree(t *testing.T) {
	root := testutil.TempRepo(t)

	err := Run(root, Options{TrackWorkctlDir: true})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	s := store.New(root)

	for _, path := range []string{
		s.ConfigPath(),
		s.StatePath(),
		s.EventsPath(),
		filepath.Join(s.WorkctlDir(), "protocol", "agent-protocol.md"),
		filepath.Join(s.WorkctlDir(), "skills", "worker.md"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected %s to exist: %v", path, err)
		}
	}
}
