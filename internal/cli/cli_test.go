package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRunPrintsHelpForNoArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(Config{
		Args:   []string{},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 0 {
		t.Fatalf("Run() code = %d, want 0", code)
	}
	if stdout.String() == "" {
		t.Fatal("expected help output on stdout")
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(Config{
		Args:   []string{"nope"},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != 2 {
		t.Fatalf("Run() code = %d, want 2", code)
	}
	if stderr.String() == "" {
		t.Fatal("expected error output on stderr")
	}
}

func TestRunInitCreatesWorkctlTree(t *testing.T) {
	root := testutil.TempRepo(t)
	var stdout, stderr bytes.Buffer

	code := Run(Config{
		Args:   []string{"init"},
		Stdout: &stdout,
		Stderr: &stderr,
		Cwd:    root,
	})

	if code != 0 {
		t.Fatalf("Run() code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if stdout.String() == "" {
		t.Fatal("expected init output on stdout")
	}
	s := store.New(root)
	if _, err := os.Stat(s.StatePath()); err != nil {
		t.Fatalf("expected state to exist: %v", err)
	}
}

func TestRunStatusPrintsHumanSummary(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	var stdout, stderr bytes.Buffer

	code := Run(Config{
		Args:   []string{"status"},
		Stdout: &stdout,
		Stderr: &stderr,
		Cwd:    root,
	})

	if code != 0 {
		t.Fatalf("Run() code = %d, want 0; stderr = %q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Project:", "Work items: 0", "Questions: 0", "Approvals: 0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q: %q", want, out)
		}
	}
}

func TestRunEventListPrintsEvents(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	var stdout, stderr bytes.Buffer

	code := Run(Config{
		Args:   []string{"event", "list"},
		Stdout: &stdout,
		Stderr: &stderr,
		Cwd:    root,
	})

	if code != 0 {
		t.Fatalf("Run() code = %d, want 0; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "repo.initialized") {
		t.Fatalf("event list output missing init event: %q", stdout.String())
	}
}

func TestRunDecisionRecordAndList(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	var recordOut, recordErr bytes.Buffer

	recordCode := Run(Config{
		Args:   []string{"decision", "record", "--id", "d1", "--summary", "Use repo-local state"},
		Stdout: &recordOut,
		Stderr: &recordErr,
		Cwd:    root,
	})

	if recordCode != 0 {
		t.Fatalf("record code = %d, want 0; stderr = %q", recordCode, recordErr.String())
	}

	var listOut, listErr bytes.Buffer
	listCode := Run(Config{
		Args:   []string{"decision", "list"},
		Stdout: &listOut,
		Stderr: &listErr,
		Cwd:    root,
	})

	if listCode != 0 {
		t.Fatalf("list code = %d, want 0; stderr = %q", listCode, listErr.String())
	}
	if !strings.Contains(listOut.String(), "Use repo-local state") {
		t.Fatalf("decision list output missing decision: %q", listOut.String())
	}
}

func TestRunRejectsUnexpectedPositionalArgs(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "status",
			args: []string{"status", "extra"},
		},
		{
			name: "event list",
			args: []string{"event", "list", "extra"},
		},
		{
			name: "decision record",
			args: []string{"decision", "record", "--id", "d1", "--summary", "Use repo-local state", "extra"},
		},
		{
			name: "decision list",
			args: []string{"decision", "list", "extra"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(Config{
				Args:   tt.args,
				Stdout: &stdout,
				Stderr: &stderr,
				Cwd:    root,
			})

			if code != 2 {
				t.Fatalf("Run() code = %d, want 2; stdout = %q; stderr = %q", code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "unexpected argument") {
				t.Fatalf("stderr missing unexpected argument error: %q", stderr.String())
			}
		})
	}
}
