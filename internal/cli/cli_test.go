package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/reconcile"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
	"github.com/sphericalkat/workctl/internal/validate"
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
	if !strings.Contains(stdout.String(), "\n  reconcile") {
		t.Fatalf("help output missing reconcile: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "event add") {
		t.Fatalf("help output missing event add: %q", stdout.String())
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

func TestRunInitSupportsTrackAndIgnoreFlags(t *testing.T) {
	root := testutil.TempRepo(t)

	if code, stderr := runCLI(root, "init", "--ignore"); code != 0 {
		t.Fatalf("init --ignore code = %d, want 0; stderr = %q", code, stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Config.TrackWorkctlDir {
		t.Fatal("TrackWorkctlDir = true after --ignore, want false")
	}
	gitignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("ReadFile(.gitignore) error = %v", err)
	}
	if !strings.Contains(string(gitignore), ".workctl/") {
		t.Fatalf(".gitignore missing .workctl/: %q", string(gitignore))
	}

	if code, stderr := runCLI(root, "init", "--track"); code != 0 {
		t.Fatalf("init --track code = %d, want 0; stderr = %q", code, stderr)
	}
	st, err = store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if !st.Config.TrackWorkctlDir {
		t.Fatal("TrackWorkctlDir = false after --track, want true")
	}
	gitignore, err = os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("ReadFile(.gitignore) error = %v", err)
	}
	if strings.Contains(string(gitignore), ".workctl/") {
		t.Fatalf(".gitignore still contains .workctl/: %q", string(gitignore))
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

func TestRunEventAddCreatesAgentVisibleEvent(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "event", "add", "--type", "review.note", "--summary", "Reviewed focused feedback", "--work", "W001", "--payload", "source=focused-review", "--payload", "severity=info", "--json")

	if code != 0 {
		t.Fatalf("event add code = %d, want 0; stderr = %q", code, stderr)
	}
	var created state.Event
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatalf("event add --json output is not JSON: %v; output = %q", err, stdout)
	}
	if created.ID == "" {
		t.Fatal("created event ID is empty")
	}
	if created.CreatedAt == "" {
		t.Fatal("created event CreatedAt is empty")
	}
	if created.Type != "review.note" || created.WorkID != "W001" || created.Actor != "workctl" {
		t.Fatalf("created event = %+v, want type/work/actor set", created)
	}
	if created.Payload["summary"] != "Reviewed focused feedback" || created.Payload["source"] != "focused-review" || created.Payload["severity"] != "info" {
		t.Fatalf("created event payload = %#v", created.Payload)
	}

	events, err := store.New(root).LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !cliHasEvent(events, "review.note") {
		t.Fatalf("event log missing review.note: %+v", events)
	}
}

func TestRunEventAddRequiresTypeAndNarrative(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing type", args: []string{"event", "add", "--summary", "Reviewed"}, want: "--type is required"},
		{name: "missing summary or payload", args: []string{"event", "add", "--type", "review.note"}, want: "--summary or --payload is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stderr := runCLI(root, tt.args...)
			if code != 2 {
				t.Fatalf("Run() code = %d, want 2; stderr = %q", code, stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Fatalf("stderr missing %q: %q", tt.want, stderr)
			}
		})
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

func TestRunIntakeQuestionApprovalCommands(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	bodyPath := filepath.Join(root, "scope-body.md")
	if err := os.WriteFile(bodyPath, []byte("Initial scope"), 0644); err != nil {
		t.Fatalf("write scope body: %v", err)
	}

	if code, stderr := runCLI(root, "intake", "start", "Build workctl"); code != 0 {
		t.Fatalf("intake start code = %d, want 0; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "intake", "draft-scope", "--body-file", bodyPath); code != 0 {
		t.Fatalf("draft-scope code = %d, want 0; stderr = %q", code, stderr)
	}
	statusCode, statusErr, statusOut := runCLIWithOutput(root, "intake", "status", "--json")
	if statusCode != 0 {
		t.Fatalf("intake status code = %d, want 0; stderr = %q", statusCode, statusErr)
	}
	if !strings.Contains(statusOut, `"status": "questioning"`) {
		t.Fatalf("intake status output missing questioning status: %q", statusOut)
	}
	if code, stderr := runCLI(root, "question", "create", "--prompt", "Which path?", "--kind", "clarification"); code != 0 {
		t.Fatalf("question create code = %d, want 0; stderr = %q", code, stderr)
	}
	questionCode, questionErr, questionOut := runCLIWithOutput(root, "question", "list", "--json")
	if questionCode != 0 {
		t.Fatalf("question list code = %d, want 0; stderr = %q", questionCode, questionErr)
	}
	if !strings.Contains(questionOut, `"prompt": "Which path?"`) {
		t.Fatalf("question list output missing prompt: %q", questionOut)
	}
	if code, stderr := runCLI(root, "question", "answer", "q-1", "--answer", "Use repo-local state"); code != 0 {
		t.Fatalf("question answer code = %d, want 0; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "approval", "answer", "scope-approval", "approve"); code != 0 {
		t.Fatalf("approval answer code = %d, want 0; stderr = %q", code, stderr)
	}
	statusCode, statusErr, statusOut = runCLIWithOutput(root, "intake", "status", "--json")
	if statusCode != 0 {
		t.Fatalf("intake status after approval code = %d, want 0; stderr = %q", statusCode, statusErr)
	}
	if !strings.Contains(statusOut, `"status": "scope_approved"`) {
		t.Fatalf("intake status output missing scope_approved status: %q", statusOut)
	}
	approvalCode, approvalErr, approvalOut := runCLIWithOutput(root, "approval", "list", "--json")
	if approvalCode != 0 {
		t.Fatalf("approval list code = %d, want 0; stderr = %q", approvalCode, approvalErr)
	}
	if !strings.Contains(approvalOut, `"answer": "approve"`) {
		t.Fatalf("approval list output missing answer: %q", approvalOut)
	}
}

func TestRunQuestionCreateAllocatesIDsInQuestionPackage(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if code, stderr := runCLI(root, "question", "create", "--prompt", "First?", "--kind", "clarification"); code != 0 {
		t.Fatalf("first question create code = %d, want 0; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "question", "create", "--prompt", "Second?", "--kind", "clarification"); code != 0 {
		t.Fatalf("second question create code = %d, want 0; stderr = %q", code, stderr)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Questions) != 2 {
		t.Fatalf("Questions length = %d, want 2", len(st.Questions))
	}
	if st.Questions[0].ID != "q-1" || st.Questions[1].ID != "q-2" {
		t.Fatalf("question IDs = %q, %q; want q-1, q-2", st.Questions[0].ID, st.Questions[1].ID)
	}
}

func TestRunQuestionCreateRejectsUnknownWorkID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr := runCLI(root, "question", "create", "--work", "missing", "--prompt", "Which path?", "--kind", "clarification")

	if code != 1 {
		t.Fatalf("question create code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, `work item "missing" not found`) {
		t.Fatalf("stderr missing unknown work error: %q", stderr)
	}
}

func TestRunWorkCommands(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if code, stderr := runCLI(root, "work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Implement work package"); code != 0 {
		t.Fatalf("work create code = %d, want 0; stderr = %q", code, stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Work) != 1 || st.Work[0].Status != state.WorkPending {
		t.Fatalf("created work = %+v, want one pending item", st.Work)
	}
	st.Work[0].Status = state.WorkReady
	if err := store.New(root).SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	nextCode, nextErr, nextOut := runCLIWithOutput(root, "work", "next", "--role", "worker", "--json")
	if nextCode != 0 {
		t.Fatalf("work next code = %d, want 0; stderr = %q", nextCode, nextErr)
	}
	if !strings.Contains(nextOut, `"id": "W001"`) {
		t.Fatalf("work next output missing W001: %q", nextOut)
	}
	if code, stderr := runCLI(root, "work", "claim", "W001", "--agent", "codex-worker-1"); code != 0 {
		t.Fatalf("work claim code = %d, want 0; stderr = %q", code, stderr)
	}
	contextCode, contextErr, contextOut := runCLIWithOutput(root, "work", "context", "W001", "--json")
	if contextCode != 0 {
		t.Fatalf("work context code = %d, want 0; stderr = %q", contextCode, contextErr)
	}
	if !strings.Contains(contextOut, `"claimed_by": "codex-worker-1"`) {
		t.Fatalf("work context output missing claim: %q", contextOut)
	}
	if code, stderr := runCLI(root, "work", "submit", "W001", "--evidence-type", "note", "--summary", "Implemented work package"); code != 0 {
		t.Fatalf("work submit code = %d, want 0; stderr = %q", code, stderr)
	}
	st, err = store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work[0].Gates = []string{"go test ./..."}
	st.Gates = append(st.Gates, state.GateRun{
		ID:       "gate-1",
		WorkID:   "W001",
		Command:  "go test ./...",
		Status:   "passed",
		ExitCode: 0,
	})
	if err := store.New(root).SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	if code, stderr := runCLI(root, "work", "complete", "W001"); code != 0 {
		t.Fatalf("work complete code = %d, want 0; stderr = %q", code, stderr)
	}
	st, err = store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Work[0].Status != state.WorkDone {
		t.Fatalf("work status = %q, want done", st.Work[0].Status)
	}
}

func TestRunWorkContextJSONPrintsAgentContextPack(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work = []state.WorkItem{
		{ID: "W000", Kind: state.WorkSpec, Role: state.RolePlanner, Status: state.WorkDone, Title: "Write API spec"},
		{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implement API", DependsOn: []string{"W000"}, Consumes: []string{"api:v1"}},
	}
	st.Contracts = []state.Contract{
		{ID: "api:v1", Provider: "W000", Consumers: []string{"W001"}, Summary: "Input API"},
	}
	st.Decisions = []state.Decision{
		{ID: "d1", Summary: "Use JSON output"},
	}
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	if err := s.AppendEvent(state.Event{ID: "evt-contract", Type: "contract.changed", Payload: map[string]any{"contract_id": "api:v1"}}); err != nil {
		t.Fatalf("AppendEvent(contract) error = %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "work", "context", "W001", "--json")

	if code != 0 {
		t.Fatalf("work context --json code = %d, want 0; stderr = %q", code, stderr)
	}
	for _, want := range []string{
		`"role": "worker"`,
		`"work":`,
		`"contracts":`,
		`"id": "api:v1"`,
		`"decisions":`,
		`"id": "d1"`,
		`"events":`,
		`"id": "evt-contract"`,
		`"dependencies":`,
		`"id": "W000"`,
		`"prompt":`,
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("work context --json missing %q: %q", want, stdout)
		}
	}
}

func TestRunWorkCreateAndUpdatePlannerGraphFields(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if code, stderr := runCLI(root,
		"work", "create",
		"--id", "W001",
		"--kind", "implementation",
		"--role", "worker",
		"--title", "Implement API",
		"--status", "pending",
		"--depends-on", "W000,W099",
		"--blocked-by", "approval:a1",
		"--context-file", "README.md",
		"--context-file", "docs/agent-protocol.md",
		"--target-file", "internal/work/work.go",
		"--test-file", "internal/work/work_test.go",
		"--allowed-write", "internal/work/work.go,internal/work/work_test.go",
		"--gate", "go test ./internal/work",
		"--consumes", "api:v1",
		"--publishes", "api:v2",
		"--claim-ttl", "90",
	); code != 0 {
		t.Fatalf("work create code = %d, want 0; stderr = %q", code, stderr)
	}

	if code, stderr := runCLI(root,
		"work", "update", "W001",
		"--status", "pending",
		"--title", "Implement updated API",
		"--kind", "integration",
		"--role", "reviewer",
		"--depends-on", "W777",
		"--blocked-by", "question:q1",
		"--context-file", "docs/agent-protocol.md",
		"--target-file", "internal/cli/cli.go",
		"--test-file", "internal/cli/cli_test.go",
		"--allowed-write", "internal/cli/cli.go",
		"--gate", "go test ./internal/cli",
		"--consumes", "api:v2",
		"--publishes", "api:v3",
		"--claim-ttl", "120",
	); code != 0 {
		t.Fatalf("work update code = %d, want 0; stderr = %q", code, stderr)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := st.Work[0]
	if item.ID != "W001" || item.Status != state.WorkPending || item.Title != "Implement updated API" || item.Kind != state.WorkIntegration || item.Role != state.RoleReviewer {
		t.Fatalf("updated work scalar fields = %+v", item)
	}
	assertStrings(t, item.DependsOn, []string{"W777"})
	assertStrings(t, item.BlockedBy, []string{"question:q1"})
	assertStrings(t, item.ContextFiles, []string{"docs/agent-protocol.md"})
	assertStrings(t, item.TargetFiles, []string{"internal/cli/cli.go"})
	assertStrings(t, item.TestFiles, []string{"internal/cli/cli_test.go"})
	assertStrings(t, item.AllowedWriteSet, []string{"internal/cli/cli.go"})
	assertStrings(t, item.Gates, []string{"go test ./internal/cli"})
	assertStrings(t, item.Consumes, []string{"api:v2"})
	assertStrings(t, item.Publishes, []string{"api:v3"})
	if item.ClaimTTLSeconds != 120 {
		t.Fatalf("ClaimTTLSeconds = %d, want 120", item.ClaimTTLSeconds)
	}
}

func TestRunWorkUpdateRejectsDoneStatus(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if code, stderr := runCLI(root, "work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Implement API"); code != 0 {
		t.Fatalf("work create code = %d, want 0; stderr = %q", code, stderr)
	}

	code, stderr := runCLI(root, "work", "update", "W001", "--status", "done")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "semantic lifecycle command") {
		t.Fatalf("stderr missing semantic lifecycle guidance: %q", stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Work[0].Status != state.WorkPending {
		t.Fatalf("work status = %q, want pending", st.Work[0].Status)
	}
}

func TestRunWorkUpdateRejectsGenericActiveStatus(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Approvals = []state.Approval{
			{ID: "a-1", Type: "plan_approval", Status: "answered", Answer: "approve"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnApproval, Title: "Blocked", BlockedBy: []string{"approval:a-1"}},
		}
	})

	code, stderr := runCLI(root, "work", "update", "W001", "--status", "implementing")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "semantic lifecycle command") {
		t.Fatalf("stderr missing semantic lifecycle guidance: %q", stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Work[0].Status != state.WorkBlockedOnApproval {
		t.Fatalf("work status = %q, want blocked_on_approval", st.Work[0].Status)
	}
	assertStrings(t, st.Work[0].BlockedBy, []string{"approval:a-1"})
}

func TestRunWorkUpdateCannotClearDependenciesAndReadyInSameCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if code, stderr := runCLI(root, "work", "create", "--id", "W000", "--kind", "implementation", "--role", "worker", "--title", "dependency"); code != 0 {
		t.Fatalf("dependency create code = %d, want 0; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "dependent", "--depends-on", "W000"); code != 0 {
		t.Fatalf("dependent create code = %d, want 0; stderr = %q", code, stderr)
	}

	code, stderr := runCLI(root, "work", "update", "W001", "--status", "ready", "--depends-on", "")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "cannot combine lifecycle-critical edits with status") {
		t.Fatalf("stderr missing lifecycle-critical status error: %q", stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := st.Work[1]
	if item.Status != state.WorkPending {
		t.Fatalf("status = %q, want pending", item.Status)
	}
	assertStrings(t, item.DependsOn, []string{"W000"})

	nextCode, nextErr, nextOut := runCLIWithOutput(root, "work", "next", "--role", "worker", "--json")
	if nextCode != 0 {
		t.Fatalf("work next code = %d, want 0; stderr = %q", nextCode, nextErr)
	}
	if strings.Contains(nextOut, "W001") {
		t.Fatalf("work next returned dependency-blocked work: %q", nextOut)
	}
}

func TestRunWorkUpdateCannotClearGateAndReadyInSameCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if code, stderr := runCLI(root, "work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "gated", "--gate", "false"); code != 0 {
		t.Fatalf("work create code = %d, want 0; stderr = %q", code, stderr)
	}

	code, stderr := runCLI(root, "work", "update", "W001", "--status", "ready", "--gate", "")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "cannot combine lifecycle-critical edits with status") {
		t.Fatalf("stderr missing lifecycle-critical status error: %q", stderr)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	item := st.Work[0]
	if item.Status != state.WorkPending {
		t.Fatalf("status = %q, want pending", item.Status)
	}
	assertStrings(t, item.Gates, []string{"false"})
}

func TestRunWorkUpdateCannotClearReadyLifecycleCriticalFields(t *testing.T) {
	tests := []struct {
		name            string
		mutateState     func(*state.State)
		args            []string
		wantField       string
		wantClaimReject bool
		assertItem      func(*testing.T, state.WorkItem)
	}{
		{
			name: "depends_on",
			mutateState: func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W000", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Incomplete dependency"},
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Dependent", DependsOn: []string{"W000"}},
				}
			},
			args:            []string{"work", "update", "W001", "--depends-on", ""},
			wantField:       "depends_on",
			wantClaimReject: true,
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				assertStrings(t, item.DependsOn, []string{"W000"})
			},
		},
		{
			name: "blocked_by",
			mutateState: func(st *state.State) {
				st.Questions = []state.Question{
					{ID: "q-1", WorkID: "W001", Status: "pending"},
				}
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
				}
			},
			args:            []string{"work", "update", "W001", "--blocked-by", ""},
			wantField:       "blocked_by",
			wantClaimReject: true,
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				assertStrings(t, item.BlockedBy, []string{"question:q-1"})
			},
		},
		{
			name: "gates",
			mutateState: func(st *state.State) {
				st.Work = []state.WorkItem{
					{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Gated", Gates: []string{"go test ./internal/cli"}},
				}
			},
			args:      []string{"work", "update", "W001", "--gate", ""},
			wantField: "gates",
			assertItem: func(t *testing.T, item state.WorkItem) {
				t.Helper()
				assertStrings(t, item.Gates, []string{"go test ./internal/cli"})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := testutil.TempRepo(t)
			if err := initx.Run(root, initx.Options{}); err != nil {
				t.Fatalf("init: %v", err)
			}
			writeCLIState(t, root, tt.mutateState)

			code, stderr := runCLI(root, tt.args...)

			if code != 1 {
				t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
			}
			if !strings.Contains(stderr, tt.wantField) {
				t.Fatalf("stderr missing %q: %q", tt.wantField, stderr)
			}
			if tt.wantClaimReject {
				claimCode, claimErr := runCLI(root, "work", "claim", "W001", "--agent", "codex-worker-1")
				if claimCode != 1 {
					t.Fatalf("work claim code = %d, want 1; stderr = %q", claimCode, claimErr)
				}
			}
			st, err := store.New(root).LoadState()
			if err != nil {
				t.Fatalf("LoadState() error = %v", err)
			}
			item := st.Work[len(st.Work)-1]
			if item.ID != "W001" || item.Status != state.WorkReady || item.ClaimedBy != "" {
				t.Fatalf("ready item changed unexpectedly: %+v", item)
			}
			tt.assertItem(t, item)
		})
	}
}

func TestRunWorkUpdateCannotClearBlockerAndSubmit(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", WorkID: "W001", Status: "pending"},
		}
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkBlockedOnQuestion, Title: "Blocked", BlockedBy: []string{"question:q-1"}},
		}
	})

	code, stderr := runCLI(root, "work", "update", "W001", "--status", "implementing", "--blocked-by", "")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "cannot combine lifecycle-critical edits with status") {
		t.Fatalf("stderr missing lifecycle-critical status error: %q", stderr)
	}
	code, stderr = runCLI(root, "work", "submit", "W001", "--evidence-type", "note", "--summary", "done")
	if code != 1 {
		t.Fatalf("work submit code = %d, want 1; stderr = %q", code, stderr)
	}
}

func TestRunWorkUpdateCannotClearGateAfterSubmit(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{
				ID:       "W001",
				Kind:     state.WorkImplementation,
				Role:     state.RoleWorker,
				Status:   state.WorkNeedsReview,
				Title:    "Submitted",
				Gates:    []string{"go test ./internal/cli"},
				Evidence: []state.Evidence{{Type: "note", Summary: "Submitted"}},
			},
		}
	})

	code, stderr := runCLI(root, "work", "update", "W001", "--gate", "")

	if code != 1 {
		t.Fatalf("work update code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "gates") {
		t.Fatalf("stderr missing gates error: %q", stderr)
	}
	code, stderr = runCLI(root, "work", "complete", "W001")
	if code != 1 {
		t.Fatalf("work complete code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "requires latest passing gate") {
		t.Fatalf("stderr missing gate completion error: %q", stderr)
	}
}

func TestRunWorkNextSkipsUnsafeTargetFile(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Unsafe", TargetFiles: []string{"../outside"}},
			{ID: "W002", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Safe", TargetFiles: []string{"internal/cli/cli.go"}},
		}
	})

	code, stderr, stdout := runCLIWithOutput(root, "work", "next", "--role", "worker", "--json")

	if code != 0 {
		t.Fatalf("work next code = %d, want 0; stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "W001") {
		t.Fatalf("work next returned unsafe item: %q", stdout)
	}
	if !strings.Contains(stdout, "W002") {
		t.Fatalf("work next did not return safe item: %q", stdout)
	}
}

func TestRunWorkRejectsUnknownSubcommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr := runCLI(root, "work", "nope")

	if code != 2 {
		t.Fatalf("Run() code = %d, want 2; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "unknown subcommand") {
		t.Fatalf("stderr missing unknown subcommand error: %q", stderr)
	}
}

func TestRunGateRunCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if code, stderr := runCLI(root, "work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Run gate", "--status", "ready"); code != 0 {
		t.Fatalf("work create code = %d, want 0; stderr = %q", code, stderr)
	}

	if code, stderr := runCLI(root, "gate", "run", "W001", "--", "go", "version"); code != 0 {
		t.Fatalf("gate run code = %d, want 0; stderr = %q", code, stderr)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Gates) != 1 {
		t.Fatalf("Gates length = %d, want 1", len(st.Gates))
	}
	if st.Gates[0].WorkID != "W001" || st.Gates[0].Command != "go version" || st.Gates[0].Status != "passed" {
		t.Fatalf("gate run = %+v, want passed go version for W001", st.Gates[0])
	}
}

func TestRunGateRunRejectsMalformedArgs(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing work id", args: []string{"gate", "run"}, want: "work id is required"},
		{name: "missing separator", args: []string{"gate", "run", "W001", "go", "version"}, want: "-- separator is required"},
		{name: "missing command", args: []string{"gate", "run", "W001", "--"}, want: "command is required"},
		{name: "unknown subcommand", args: []string{"gate", "nope"}, want: "unknown subcommand"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stderr := runCLI(root, tt.args...)
			if code != 2 {
				t.Fatalf("Run() code = %d, want 2; stderr = %q", code, stderr)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Fatalf("stderr missing %q: %q", tt.want, stderr)
			}
		})
	}
}

func TestRunContractCommands(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Contracts = []state.Contract{
		{ID: "api:v1", Provider: "W001", Consumers: []string{"W002"}, Summary: "Public API v1"},
	}
	st.Work = []state.WorkItem{
		{ID: "W002", Kind: state.WorkIntegration, Role: state.RoleWorker, Status: state.WorkReady, Title: "Consumer", Consumes: []string{"api:v1"}},
	}
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	listCode, listErr, listOut := runCLIWithOutput(root, "contract", "list", "--json")
	if listCode != 0 {
		t.Fatalf("contract list code = %d, want 0; stderr = %q", listCode, listErr)
	}
	if !strings.Contains(listOut, `"id": "api:v1"`) {
		t.Fatalf("contract list output missing api:v1: %q", listOut)
	}
	impactCode, impactErr, impactOut := runCLIWithOutput(root, "contract", "impact", "api:v1", "--json")
	if impactCode != 0 {
		t.Fatalf("contract impact code = %d, want 0; stderr = %q", impactCode, impactErr)
	}
	if !strings.Contains(impactOut, `"id": "W002"`) {
		t.Fatalf("contract impact output missing W002: %q", impactOut)
	}
	if code, stderr := runCLI(root, "contract", "changed", "api:v1", "--summary", "Changed response shape"); code != 0 {
		t.Fatalf("contract changed code = %d, want 0; stderr = %q", code, stderr)
	}
	events, err := s.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if !cliHasEvent(events, "contract.changed") || !cliHasEvent(events, "contract.impacted") {
		t.Fatalf("expected contract events, got %+v", events)
	}
}

func TestRunContractCreateCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if code, stderr := runCLI(root,
		"contract", "create",
		"--id", "api:v1",
		"--provider", "W001",
		"--consumer", "W002,W003",
		"--summary", "Public API",
		"--invariant", "Response is JSON",
		"--example", "GET /v1/items",
		"--verification", "go test ./internal/api",
		"--open-risk", "Schema may change",
	); code != 0 {
		t.Fatalf("contract create code = %d, want 0; stderr = %q", code, stderr)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Contracts) != 1 {
		t.Fatalf("Contracts length = %d, want 1", len(st.Contracts))
	}
	c := st.Contracts[0]
	if c.ID != "api:v1" || c.Provider != "W001" || c.Summary != "Public API" || c.Verification != "go test ./internal/api" {
		t.Fatalf("contract scalar fields = %+v", c)
	}
	assertStrings(t, c.Consumers, []string{"W002", "W003"})
	assertStrings(t, c.Invariants, []string{"Response is JSON"})
	assertStrings(t, c.Examples, []string{"GET /v1/items"})
	assertStrings(t, c.OpenRisks, []string{"Schema may change"})
}

func TestRunContractRejectsUnknownSubcommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr := runCLI(root, "contract", "nope")

	if code != 2 {
		t.Fatalf("Run() code = %d, want 2; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "unknown subcommand") {
		t.Fatalf("stderr missing unknown subcommand error: %q", stderr)
	}
}

func TestRunApprovalCreateAndAnswerValidatesExactOptions(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	if code, stderr := runCLI(root,
		"approval", "create",
		"--id", "plan-approval",
		"--type", "plan_approval",
		"--title", "Approve plan",
		"--summary", "Approve the drafted plan",
		"--artifact", ".workctl/artifacts/plan.md",
		"--option", "approve,revise",
	); code != 0 {
		t.Fatalf("approval create code = %d, want 0; stderr = %q", code, stderr)
	}

	if code, stderr := runCLI(root, "approval", "answer", "plan-approval", "approved"); code != 1 {
		t.Fatalf("invalid approval answer code = %d, want 1; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "approval", "answer", "plan-approval", "approve"); code != 0 {
		t.Fatalf("approval answer code = %d, want 0; stderr = %q", code, stderr)
	}
}

func TestRunQuestionAnswerRejectsAnswerOutsideOptions(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Questions = []state.Question{
			{ID: "q-1", Kind: "clarification", Status: "pending", Prompt: "Choose", Options: []string{"left", "right"}},
		}
	})

	code, stderr := runCLI(root, "question", "answer", "q-1", "--answer", "middle")

	if code != 1 {
		t.Fatalf("question answer code = %d, want 1; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "not one of its options") {
		t.Fatalf("stderr missing options error: %q", stderr)
	}
}

func TestRunApprovalCreatePrintsGeneratedID(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "approval", "create", "--type", "plan_approval", "--title", "Approve plan")

	if code != 0 {
		t.Fatalf("approval create code = %d, want 0; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "approval-") {
		t.Fatalf("approval create output missing generated ID: %q", stdout)
	}
}

func TestRunApprovalCreateJSONPrintsCreatedApproval(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "approval", "create", "--type", "plan_approval", "--title", "Approve plan", "--json")

	if code != 0 {
		t.Fatalf("approval create --json code = %d, want 0; stderr = %q", code, stderr)
	}
	var created state.Approval
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatalf("approval create --json output is not JSON: %v; output = %q", err, stdout)
	}
	if !strings.HasPrefix(created.ID, "approval-") {
		t.Fatalf("created ID = %q, want approval-*", created.ID)
	}
	if created.Status != "pending" {
		t.Fatalf("created Status = %q, want pending", created.Status)
	}
}

func TestRunIntakeDraftAndApprovePlan(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	bodyPath := filepath.Join(root, "plan-body.md")
	if err := os.WriteFile(bodyPath, []byte("Planned graph"), 0644); err != nil {
		t.Fatalf("write plan body: %v", err)
	}

	if code, stderr := runCLI(root, "intake", "draft-plan", "--body-file", bodyPath); code != 0 {
		t.Fatalf("draft-plan code = %d, want 0; stderr = %q", code, stderr)
	}
	if code, stderr := runCLI(root, "intake", "approve-plan"); code != 0 {
		t.Fatalf("approve-plan code = %d, want 0; stderr = %q", code, stderr)
	}

	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if st.Intake.PlanPath != ".workctl/artifacts/plan.md" {
		t.Fatalf("Intake.PlanPath = %q, want .workctl/artifacts/plan.md", st.Intake.PlanPath)
	}
	for _, approval := range st.Approvals {
		if approval.Type == "plan_approval" && approval.Answer == "approve" {
			return
		}
	}
	t.Fatalf("expected answered plan_approval, approvals = %+v", st.Approvals)
}

func TestRunValidateCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "validate")

	if code != 0 {
		t.Fatalf("validate code = %d, want 0; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Validation OK") {
		t.Fatalf("validate output missing success: %q", stdout)
	}

	writeCLIState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implementation", DependsOn: []string{"W404"}},
		}
	})

	code, stderr, stdout = runCLIWithOutput(root, "validate")

	if code != 1 {
		t.Fatalf("validate code = %d, want 1; stdout = %q; stderr = %q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "work.dependency_unknown") {
		t.Fatalf("validate output missing finding code: %q", stdout)
	}
}

func TestRunValidateJSONCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "validate", "--json")

	if code != 0 {
		t.Fatalf("validate --json code = %d, want 0; stderr = %q", code, stderr)
	}
	var result validate.Result
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("validate --json output is not JSON: %v; output = %q", err, stdout)
	}
	if !result.OK {
		t.Fatalf("validate --json OK = false, want true: %+v", result)
	}
}

func TestRunReconcileCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Ready worker"},
		}
	})

	code, stderr, stdout := runCLIWithOutput(root, "reconcile")

	if code != 0 {
		t.Fatalf("reconcile code = %d, want 0; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Ready: 1") {
		t.Fatalf("reconcile output missing ready count: %q", stdout)
	}
}

func TestRunReconcileJSONCommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	writeCLIState(t, root, func(st *state.State) {
		st.Work = []state.WorkItem{
			{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkPending, Title: "Ready worker"},
		}
	})

	code, stderr, stdout := runCLIWithOutput(root, "reconcile", "--json")

	if code != 0 {
		t.Fatalf("reconcile --json code = %d, want 0; stderr = %q", code, stderr)
	}
	var summary reconcile.Summary
	if err := json.Unmarshal([]byte(stdout), &summary); err != nil {
		t.Fatalf("reconcile --json output is not JSON: %v; output = %q", err, stdout)
	}
	if summary.Ready != 1 {
		t.Fatalf("summary.Ready = %d, want 1", summary.Ready)
	}
}

func TestRunAgentPromptPrintsHumanPrompt(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "agent", "prompt", "--role", "coordinator")

	if code != 0 {
		t.Fatalf("agent prompt code = %d, want 0; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "only role") || !strings.Contains(stdout, "talks to humans") {
		t.Fatalf("agent prompt output missing coordinator rule: %q", stdout)
	}
}

func TestRunAgentPromptPrintsJSONPack(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	s := store.New(root)
	st, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	st.Work = []state.WorkItem{
		{ID: "W001", Kind: state.WorkImplementation, Role: state.RoleWorker, Status: state.WorkReady, Title: "Implement", Consumes: []string{"api:v1"}},
	}
	st.Contracts = []state.Contract{
		{ID: "api:v1", Provider: "W000", Consumers: []string{"W001"}, Summary: "Input API"},
	}
	if err := s.SaveState(st); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "agent", "prompt", "--role", "worker", "--work", "W001", "--json")

	if code != 0 {
		t.Fatalf("agent prompt code = %d, want 0; stderr = %q", code, stderr)
	}
	for _, want := range []string{`"role": "worker"`, `"id": "W001"`, `"contracts":`} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("agent prompt json missing %q: %q", want, stdout)
		}
	}
}

func TestRunAgentPromptWorkerRequiresWork(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr, stdout := runCLIWithOutput(root, "agent", "prompt", "--role", "worker")

	if code == 0 {
		t.Fatalf("agent prompt code = %d, want nonzero; stdout = %q", code, stdout)
	}
	if stderr == "" {
		t.Fatal("expected error output on stderr")
	}
}

func TestRunAgentRejectsUnknownSubcommand(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}

	code, stderr := runCLI(root, "agent", "nope")

	if code != 2 {
		t.Fatalf("Run() code = %d, want 2; stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "unknown subcommand") {
		t.Fatalf("stderr missing unknown subcommand error: %q", stderr)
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
			name: "event add",
			args: []string{"event", "add", "--type", "review.note", "--summary", "Reviewed", "extra"},
		},
		{
			name: "decision record",
			args: []string{"decision", "record", "--id", "d1", "--summary", "Use repo-local state", "extra"},
		},
		{
			name: "decision list",
			args: []string{"decision", "list", "extra"},
		},
		{
			name: "intake status",
			args: []string{"intake", "status", "extra"},
		},
		{
			name: "question list",
			args: []string{"question", "list", "extra"},
		},
		{
			name: "approval list",
			args: []string{"approval", "list", "extra"},
		},
		{
			name: "work create",
			args: []string{"work", "create", "--id", "W001", "--kind", "implementation", "--role", "worker", "--title", "Implement", "extra"},
		},
		{
			name: "work next",
			args: []string{"work", "next", "--role", "worker", "extra"},
		},
		{
			name: "work claim",
			args: []string{"work", "claim", "W001", "--agent", "codex-worker-1", "extra"},
		},
		{
			name: "work context",
			args: []string{"work", "context", "W001", "--json", "extra"},
		},
		{
			name: "work submit",
			args: []string{"work", "submit", "W001", "--evidence-type", "note", "--summary", "Implemented", "extra"},
		},
		{
			name: "work complete",
			args: []string{"work", "complete", "W001", "extra"},
		},
		{
			name: "contract list",
			args: []string{"contract", "list", "--json", "extra"},
		},
		{
			name: "contract impact",
			args: []string{"contract", "impact", "api:v1", "--json", "extra"},
		},
		{
			name: "contract changed",
			args: []string{"contract", "changed", "api:v1", "--summary", "Changed", "extra"},
		},
		{
			name: "agent prompt",
			args: []string{"agent", "prompt", "--role", "coordinator", "extra"},
		},
		{
			name: "validate",
			args: []string{"validate", "extra"},
		},
		{
			name: "reconcile",
			args: []string{"reconcile", "extra"},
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

func cliHasEvent(events []state.Event, eventType string) bool {
	for _, evt := range events {
		if evt.Type == eventType {
			return true
		}
	}
	return false
}

func assertStrings(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len(%#v) = %d, want %d", got, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q in %#v", i, got[i], want[i], got)
		}
	}
}

func runCLI(root string, args ...string) (int, string) {
	code, stderr, _ := runCLIWithOutput(root, args...)
	return code, stderr
}

func runCLIWithOutput(root string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(Config{
		Args:   args,
		Stdout: &stdout,
		Stderr: &stderr,
		Cwd:    root,
	})
	return code, stderr.String(), stdout.String()
}

func writeCLIState(t *testing.T, root string, mutate func(*state.State)) {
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
