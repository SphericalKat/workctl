package cli

import (
	"bytes"
	"encoding/json"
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
	var readyWork []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Role   string `json:"role"`
		Title  string `json:"title"`
	}
	if err := json.Unmarshal(out.Bytes(), &readyWork); err != nil {
		t.Fatalf("work next output is not JSON: %v; output=%q", err, out.String())
	}
	if len(readyWork) != 1 {
		t.Fatalf("work next returned %d items, want 1: %+v", len(readyWork), readyWork)
	}
	if readyWork[0].ID != "W001" || readyWork[0].Status != "ready" || readyWork[0].Role != "worker" || readyWork[0].Title != "Create demo file" {
		t.Fatalf("work next returned %+v, want W001 ready worker Create demo file", readyWork[0])
	}
	if code := run("validate"); code != 0 {
		t.Fatalf("validate code=%d stdout=%s stderr=%s", code, out.String(), errb.String())
	}
}
