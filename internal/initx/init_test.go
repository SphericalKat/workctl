package initx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
		filepath.Join(s.WorkctlDir(), "protocol", "schemas", "state.schema.json"),
		filepath.Join(s.WorkctlDir(), "protocol", "schemas", "event.schema.json"),
		filepath.Join(s.WorkctlDir(), "skills", "coordinator.md"),
		filepath.Join(s.WorkctlDir(), "skills", "worker.md"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected %s to exist: %v", path, err)
		}
	}

	assertFileContains(t, filepath.Join(s.WorkctlDir(), "protocol", "agent-protocol.md"), "State mutation")
	assertFileContains(t, filepath.Join(s.WorkctlDir(), "skills", "coordinator.md"), "only role that talks to the human")
	assertFileContains(t, filepath.Join(s.WorkctlDir(), "skills", "worker.md"), "Do not ask the human directly")
}

func assertFileContains(t *testing.T, path, want string) {
	t.Helper()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if !strings.Contains(string(body), want) {
		t.Fatalf("%s does not contain %q", path, want)
	}
}

func TestInitIsIdempotentWhenStateExists(t *testing.T) {
	root := testutil.TempRepo(t)
	s := store.New(root)

	if err := Run(root, Options{TrackWorkctlDir: true}); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	firstState, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() after first Run() error = %v", err)
	}
	firstState.InitializedAt = "2001-02-03T04:05:06Z"
	if err := s.SaveState(firstState); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	if err := Run(root, Options{TrackWorkctlDir: false}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	secondState, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() after second Run() error = %v", err)
	}
	if secondState.InitializedAt != firstState.InitializedAt {
		t.Fatalf("InitializedAt changed on second Run(): got %q, want %q", secondState.InitializedAt, firstState.InitializedAt)
	}
	if secondState.Config.TrackWorkctlDir != firstState.Config.TrackWorkctlDir {
		t.Fatalf("config changed on second Run(): got %t, want %t", secondState.Config.TrackWorkctlDir, firstState.Config.TrackWorkctlDir)
	}

	events, err := s.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	initEvents := 0
	for _, event := range events {
		if event.Type == "repo.initialized" {
			initEvents++
		}
	}
	if initEvents != 1 {
		t.Fatalf("repo.initialized event count = %d, want 1", initEvents)
	}
}

func TestInitRequiresStoreLockForMutations(t *testing.T) {
	root := testutil.TempRepo(t)
	s := store.New(root)
	if err := s.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}
	lock, err := s.TryLock()
	if err != nil {
		t.Fatalf("TryLock() error = %v", err)
	}
	defer lock.Close()

	err = Run(root, Options{TrackWorkctlDir: true})
	if err == nil {
		t.Fatal("Run() succeeded while store lock was held")
	}

	for _, path := range []string{s.ConfigPath(), s.StatePath(), s.EventsPath()} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s not to exist while locked, stat error = %v", path, err)
		}
	}
}
