package initx

import (
	"bufio"
	"bytes"
	"encoding/json"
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

func TestInitIgnoreWorkctlAddsGitignoreEntryAndConfig(t *testing.T) {
	root := testutil.TempRepo(t)

	if err := Run(root, Options{TrackWorkctlDir: false}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Config.TrackWorkctlDir {
		t.Fatal("TrackWorkctlDir = true, want false")
	}
	assertFileContains(t, filepath.Join(root, ".gitignore"), ".workctl/")
}

func TestInitTrackWorkctlRemovesGitignoreEntryAndConfig(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("dist/\n.workctl/\n"), 0644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	if err := Run(root, Options{TrackWorkctlDir: true}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if !st.Config.TrackWorkctlDir {
		t.Fatal("TrackWorkctlDir = false, want true")
	}
	assertFileContains(t, filepath.Join(root, ".gitignore"), "dist/")
	assertFileDoesNotContain(t, filepath.Join(root, ".gitignore"), ".workctl/")
}

func TestInitWritesAccurateProtocolSemantics(t *testing.T) {
	root := testutil.TempRepo(t)

	err := Run(root, Options{TrackWorkctlDir: true})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	s := store.New(root)

	protocolPath := filepath.Join(s.WorkctlDir(), "protocol", "agent-protocol.md")
	assertFileContains(t, protocolPath, "State-changing commands append the corresponding event before saving the updated state")
	assertFileContains(t, protocolPath, "Required gates must pass before work completion")
	assertFileContains(t, protocolPath, "Stale claims are handled by reconcile")
	assertFileDoesNotContainFold(t, protocolPath, "validate checks stale claims")
	assertFileDoesNotContainFold(t, protocolPath, "gate waiver")
	assertFileDoesNotContainFold(t, protocolPath, "gate waivers")
	assertFileDoesNotContainFold(t, protocolPath, "unless an approval waives")
	assertFileDoesNotContainFold(t, protocolPath, "question or approval")
}

func TestInitWritesSchemaCompatibleJSONArtifacts(t *testing.T) {
	root := testutil.TempRepo(t)

	err := Run(root, Options{TrackWorkctlDir: true})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	s := store.New(root)

	assertValidJSONFile(t, filepath.Join(s.WorkctlDir(), "protocol", "schemas", "state.schema.json"))
	assertValidJSONFile(t, filepath.Join(s.WorkctlDir(), "protocol", "schemas", "event.schema.json"))

	var stateDoc map[string]json.RawMessage
	stateBody, err := os.ReadFile(s.StatePath())
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", s.StatePath(), err)
	}
	if err := json.Unmarshal(stateBody, &stateDoc); err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", s.StatePath(), err)
	}
	for _, field := range []string{"approvals", "questions", "decisions", "contracts", "work", "gates"} {
		raw, ok := stateDoc[field]
		if !ok {
			t.Fatalf("state field %q is missing", field)
		}
		if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
			t.Fatalf("state field %q is not a JSON array: raw = %s", field, raw)
		}
		var values []any
		if err := json.Unmarshal(raw, &values); err != nil {
			t.Fatalf("state field %q is not a JSON array: %v; raw = %s", field, err, raw)
		}
	}

	event := firstEvent(t, s.EventsPath())
	for _, field := range []string{"id", "type", "actor", "created_at"} {
		raw, ok := event[field]
		if !ok {
			t.Fatalf("event field %q is missing", field)
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatalf("event field %q is not a string: %v; raw = %s", field, err, raw)
		}
		if value == "" {
			t.Fatalf("event field %q is empty", field)
		}
	}
}

func assertValidJSONFile(t *testing.T, path string) {
	t.Helper()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", path, err)
	}
}

func firstEvent(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("Open(%s) error = %v", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			t.Fatalf("reading first event from %s: %v", path, err)
		}
		t.Fatalf("%s has no events", path)
	}
	var event map[string]json.RawMessage
	if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
		t.Fatalf("json.Unmarshal(first event in %s) error = %v", path, err)
	}
	return event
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

func assertFileDoesNotContain(t *testing.T, path, unwanted string) {
	t.Helper()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if strings.Contains(string(body), unwanted) {
		t.Fatalf("%s contains %q", path, unwanted)
	}
}

func assertFileDoesNotContainFold(t *testing.T, path, unwanted string) {
	t.Helper()

	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	if strings.Contains(strings.ToLower(string(body)), strings.ToLower(unwanted)) {
		t.Fatalf("%s contains %q", path, unwanted)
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
	if secondState.Config.TrackWorkctlDir {
		t.Fatal("TrackWorkctlDir = true after second Run(), want false")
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
