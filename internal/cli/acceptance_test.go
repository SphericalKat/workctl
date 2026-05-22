package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIEndToEndCoordinatorWorkerFlow(t *testing.T) {
	root := t.TempDir()
	var out, errb bytes.Buffer

	run := func(args ...string) int {
		out.Reset()
		errb.Reset()
		return Run(Config{Args: args, Stdout: &out, Stderr: &errb, Cwd: root})
	}

	if code := run("init"); code != 0 {
		t.Fatalf("init code=%d stderr=%s", code, errb.String())
	}
	scope := filepath.Join(root, "scope.md")
	if writeErr := os.WriteFile(scope, []byte("# Scope\n\nBuild a demo.\n"), 0644); writeErr != nil {
		t.Fatalf("write scope: %v", writeErr)
	}
	if code := run("intake", "start", "build a demo"); code != 0 {
		t.Fatalf("intake start code=%d stderr=%s", code, errb.String())
	}
	if code := run("intake", "draft-scope", "--body-file", scope); code != 0 {
		t.Fatalf("draft scope code=%d stderr=%s", code, errb.String())
	}
	if code := run("intake", "approve-scope"); code != 0 {
		t.Fatalf("approve scope code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Create demo file"); code != 0 {
		t.Fatalf("work create code=%d stderr=%s", code, errb.String())
	}
	if code := run("reconcile"); code != 0 {
		t.Fatalf("reconcile code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "next", "--role", "worker", "--json"); code != 0 {
		t.Fatalf("work next code=%d stderr=%s", code, errb.String())
	}
	if out.String() == "" {
		t.Fatal("expected ready work JSON")
	}
	if code := run("validate"); code != 0 {
		t.Fatalf("validate code=%d stdout=%s stderr=%s", code, out.String(), errb.String())
	}
}
