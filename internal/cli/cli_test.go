package cli

import (
	"bytes"
	"testing"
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
