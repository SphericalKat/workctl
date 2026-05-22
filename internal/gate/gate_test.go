package gate

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRunGateRecordsPassingCommand(t *testing.T) {
	root := initializedRepo(t)
	addWork(t, root, "W001")

	run, err := Run(root, "W001", Command{Name: "go", Args: []string{"version"}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if run.WorkID != "W001" {
		t.Fatalf("WorkID = %q, want W001", run.WorkID)
	}
	if run.Command != "go version" {
		t.Fatalf("Command = %q, want go version", run.Command)
	}
	if run.Status != "passed" {
		t.Fatalf("Status = %q, want passed", run.Status)
	}
	if run.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, want 0", run.ExitCode)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Gates) != 1 {
		t.Fatalf("Gates length = %d, want 1", len(st.Gates))
	}
	if st.Gates[0] != run {
		t.Fatalf("stored gate = %+v, want %+v", st.Gates[0], run)
	}

	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !hasEvent(events, "gate.passed") {
		t.Fatalf("events missing gate.passed: %+v", events)
	}
}

func TestRunGateRecordsFailingCommand(t *testing.T) {
	root := initializedRepo(t)
	addWork(t, root, "W001")

	run, err := Run(root, "W001", Command{Name: "go", Args: []string{"test", "./does-not-exist"}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if run.Status != "failed" {
		t.Fatalf("Status = %q, want failed", run.Status)
	}
	if run.ExitCode == 0 {
		t.Fatal("ExitCode = 0, want non-zero")
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Gates) != 1 {
		t.Fatalf("Gates length = %d, want 1", len(st.Gates))
	}
	if st.Gates[0].Status != "failed" {
		t.Fatalf("stored gate status = %q, want failed", st.Gates[0].Status)
	}

	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !hasEvent(events, "gate.failed") {
		t.Fatalf("events missing gate.failed: %+v", events)
	}
}

func TestRunGateFailureReturnsReviewStatesToImplementing(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkVerifying, state.WorkNeedsReview} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			writeGateState(t, root, func(st *state.State) {
				st.Work = append(st.Work, state.WorkItem{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Gate work"})
			})

			run, err := Run(root, "W001", Command{Name: "go", Args: []string{"test", "./does-not-exist"}})

			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if run.Status != "failed" {
				t.Fatalf("Status = %q, want failed", run.Status)
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			if st.Work[0].Status != state.WorkImplementing {
				t.Fatalf("Work.Status = %q, want %q", st.Work[0].Status, state.WorkImplementing)
			}
		})
	}
}

func TestRunGateWritesLogFile(t *testing.T) {
	root := initializedRepo(t)
	addWork(t, root, "W001")

	run, err := Run(root, "W001", Command{Name: "go", Args: []string{"version"}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if run.OutputPath == "" {
		t.Fatal("OutputPath is empty")
	}
	if !strings.HasPrefix(run.OutputPath, ".workctl/logs/gate-W001-") {
		t.Fatalf("OutputPath = %q, want gate log path", run.OutputPath)
	}

	data, err := os.ReadFile(filepath.Join(root, run.OutputPath))
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", run.OutputPath, err)
	}
	if !strings.Contains(string(data), "go version") {
		t.Fatalf("log file missing command output: %q", string(data))
	}
}

func TestRunGateEncodesWorkIDInLogFilename(t *testing.T) {
	root := initializedRepo(t)
	addWork(t, root, "../W 001/slash")

	run, err := Run(root, "../W 001/slash", Command{Name: "go", Args: []string{"version"}})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !strings.HasPrefix(run.OutputPath, ".workctl/logs/gate-") {
		t.Fatalf("OutputPath = %q, want gate log path", run.OutputPath)
	}
	if strings.Contains(run.OutputPath, "..") {
		t.Fatalf("OutputPath = %q, want encoded path without traversal", run.OutputPath)
	}

	logsDir := filepath.Join(root, ".workctl", "logs")
	fullPath := filepath.Join(root, filepath.FromSlash(run.OutputPath))
	rel, err := filepath.Rel(logsDir, fullPath)
	if err != nil {
		t.Fatalf("Rel() error = %v", err)
	}
	if rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." || filepath.IsAbs(rel) {
		t.Fatalf("OutputPath = %q escapes logs dir", run.OutputPath)
	}

	if _, err := os.Stat(fullPath); err != nil {
		t.Fatalf("Stat(%q) error = %v", fullPath, err)
	}
}

func TestRunGateRejectsUnknownWorkIDBeforeRunningCommand(t *testing.T) {
	root := initializedRepo(t)
	touched := filepath.Join(root, "should-not-exist")

	_, err := Run(root, "W404", Command{Name: "sh", Args: []string{"-c", "touch " + strconv.Quote(touched)}})

	if err == nil {
		t.Fatal("Run() error = nil, want unknown work error")
	}
	if _, statErr := os.Stat(touched); !os.IsNotExist(statErr) {
		t.Fatalf("command appears to have run, stat error = %v", statErr)
	}
	st, loadErr := store.New(root).LoadState()
	if loadErr != nil {
		t.Fatalf("LoadState() error = %v", loadErr)
	}
	if len(st.Gates) != 0 {
		t.Fatalf("Gates length = %d, want 0", len(st.Gates))
	}
}

func TestRunGateRejectsTerminalWorkBeforeRunningCommand(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkDone, state.WorkFailed, state.WorkAbandoned} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			touched := filepath.Join(root, "should-not-exist")
			writeGateState(t, root, func(st *state.State) {
				st.Work = append(st.Work, state.WorkItem{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Terminal work"})
			})

			_, err := Run(root, "W001", Command{Name: "sh", Args: []string{"-c", "touch " + strconv.Quote(touched)}})

			if err == nil {
				t.Fatal("Run() error = nil, want terminal work error")
			}
			if _, statErr := os.Stat(touched); !os.IsNotExist(statErr) {
				t.Fatalf("command appears to have run, stat error = %v", statErr)
			}
			st, loadErr := store.New(root).LoadState()
			if loadErr != nil {
				t.Fatalf("LoadState() error = %v", loadErr)
			}
			if len(st.Gates) != 0 {
				t.Fatalf("Gates length = %d, want 0", len(st.Gates))
			}
		})
	}
}

func TestRunGateRejectsNonExecutableWorkBeforeRunningCommand(t *testing.T) {
	for _, status := range []state.WorkStatus{state.WorkPending, state.WorkBlockedOnQuestion, state.WorkBlockedOnApproval} {
		t.Run(string(status), func(t *testing.T) {
			root := initializedRepo(t)
			touched := filepath.Join(root, "should-not-exist")
			writeGateState(t, root, func(st *state.State) {
				st.Work = append(st.Work, state.WorkItem{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: status, Title: "Inactive work"})
			})

			_, err := Run(root, "W001", Command{Name: "sh", Args: []string{"-c", "touch " + strconv.Quote(touched)}})

			if err == nil {
				t.Fatal("Run() error = nil, want non-executable work error")
			}
			if _, statErr := os.Stat(touched); !os.IsNotExist(statErr) {
				t.Fatalf("command appears to have run, stat error = %v", statErr)
			}
		})
	}
}

func TestRunGateMergesResultIntoLatestState(t *testing.T) {
	root := initializedRepo(t)
	addWork(t, root, "W001")
	started := filepath.Join(root, "gate-started")

	done := make(chan error, 1)
	go func() {
		_, err := Run(root, "W001", Command{Name: "sh", Args: []string{"-c", "touch gate-started; sleep 1"}})
		done <- err
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("gate command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	writeGateState(t, root, func(st *state.State) {
		st.Work = append(st.Work, state.WorkItem{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Concurrent work"})
	})

	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if findWorkIndex(st.Work, "W002") < 0 {
		t.Fatalf("concurrent work missing after gate save: %+v", st.Work)
	}
	if len(st.Gates) != 1 {
		t.Fatalf("Gates length = %d, want 1", len(st.Gates))
	}
}

func TestCommandStringQuotesAmbiguousArgs(t *testing.T) {
	cmd := Command{Name: "go", Args: []string{"test", "./..."}}
	if got := commandString(cmd); got != "go test ./..." {
		t.Fatalf("commandString() = %q, want go test ./...", got)
	}

	cmd = Command{Name: "tool", Args: []string{"two words", "", "quote\"here", "plain"}}
	want := `tool "two words" "" "quote\"here" plain`
	if got := commandString(cmd); got != want {
		t.Fatalf("commandString() = %q, want %q", got, want)
	}
}

func addWork(t *testing.T, root string, id string) {
	t.Helper()
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work = append(st.Work, state.WorkItem{ID: id, Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Gate work"})
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
}

func writeGateState(t *testing.T, root string, mutate func(*state.State)) {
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

func initializedRepo(t *testing.T) string {
	t.Helper()
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	return root
}

func hasEvent(events []state.Event, eventType string) bool {
	for _, evt := range events {
		if evt.Type == eventType {
			return true
		}
	}
	return false
}
