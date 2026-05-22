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
	if writeErr := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n"), 0644); writeErr != nil {
		t.Fatalf("write README: %v", writeErr)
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
	plan := filepath.Join(root, "plan.md")
	if writeErr := os.WriteFile(plan, []byte("# Plan\n\nCreate the graph.\n"), 0644); writeErr != nil {
		t.Fatalf("write plan: %v", writeErr)
	}
	if code := run("intake", "draft-plan", "--body-file", plan); code != 0 {
		t.Fatalf("draft plan code=%d stderr=%s", code, errb.String())
	}
	if code := run("intake", "approve-plan"); code != 0 {
		t.Fatalf("approve plan code=%d stderr=%s", code, errb.String())
	}
	if code := run("approval", "create", "--id", "artifact-approval", "--type", "artifact_approval", "--title", "Approve artifact", "--summary", "Approve demo artifact", "--artifact", "demo.txt", "--option", "approve,reject"); code != 0 {
		t.Fatalf("approval create code=%d stderr=%s", code, errb.String())
	}
	if code := run("approval", "answer", "artifact-approval", "approve"); code != 0 {
		t.Fatalf("approval answer code=%d stderr=%s", code, errb.String())
	}
	if code := run("contract", "create", "--id", "demo:file", "--provider", "W001", "--consumer", "W002", "--summary", "Demo file contract", "--invariant", "demo.txt exists", "--example", "cat demo.txt", "--verification", "test -f demo.txt", "--open-risk", "None"); code != 0 {
		t.Fatalf("contract create code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "create", "--id", "W000", "--kind", "research", "--role", "planner", "--title", "Prepare demo plan", "--status", "ready"); code != 0 {
		t.Fatalf("dependency work create code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "claim", "W000", "--agent", "planner-1"); code != 0 {
		t.Fatalf("dependency work claim code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "submit", "W000", "--evidence-type", "note", "--summary", "Prepared demo plan"); code != 0 {
		t.Fatalf("dependency work submit code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "complete", "W000"); code != 0 {
		t.Fatalf("dependency work complete code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Create demo file", "--depends-on", "W000", "--context-file", "scope.md", "--target-file", "demo.txt", "--test-file", "demo_test.txt", "--allowed-write", "demo.txt", "--gate", "true", "--publishes", "demo:file"); code != 0 {
		t.Fatalf("work create code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "create", "--id", "W002", "--kind", "integration", "--role", "worker", "--title", "Consume demo file", "--depends-on", "W001", "--consumes", "demo:file"); code != 0 {
		t.Fatalf("consumer work create code=%d stderr=%s", code, errb.String())
	}
	if code := run("work", "update", "W002", "--status", "blocked_on_approval", "--blocked-by", "artifact-approval"); code != 0 {
		t.Fatalf("work update code=%d stderr=%s", code, errb.String())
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
	if code := run("gate", "run", "W001", "--", "true"); code != 0 {
		t.Fatalf("gate run code=%d stderr=%s", code, errb.String())
	}
	if code := run("validate"); code != 0 {
		t.Fatalf("validate code=%d stdout=%s stderr=%s", code, out.String(), errb.String())
	}
}
