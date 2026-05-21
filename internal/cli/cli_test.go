package cli

import (
	"bytes"
	"os"
	"testing"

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
