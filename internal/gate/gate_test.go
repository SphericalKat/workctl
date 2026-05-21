package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRunGateRecordsPassingCommand(t *testing.T) {
	root := initializedRepo(t)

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

func TestRunGateWritesLogFile(t *testing.T) {
	root := initializedRepo(t)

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
