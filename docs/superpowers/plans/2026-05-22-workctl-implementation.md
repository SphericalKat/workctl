# workctl Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the full `workctl` CLI control-plane product described in `docs/superpowers/specs/2026-05-22-workctl-design.md`.

**Architecture:** `workctl` is a Go CLI with repo-local storage under `.workctl/`. External harnesses launch agents; `workctl` provides the durable state machine, role prompts, questions, approvals, work graph, contracts, events, gates, validation, and reconcile behavior. State mutation goes through CLI commands only.

**Review hardening note, 2026-05-22:** Blockers are typed: `question:<id>` and `approval:<id>` refer to unresolved questions and pending approvals, while unprefixed blockers are work IDs. Validation rejects unknown gate work references, absolute or escaping repo path fields, and active work items with overlapping non-empty allowed write sets.

**Final review hardening note, 2026-05-22:** Validation remains compatible with legacy bare question and approval blocker IDs when the referenced question or approval exists, but `question:<id>` and `approval:<id>` remain the documented form. Allowed write conflicts include path containment overlaps. `workctl init` defaults to tracking `.workctl/`; `--ignore` records the ignore choice in state config and `.gitignore`, while `--track` removes the `.workctl/` ignore entry.

**Planner command surface note, 2026-05-22:** Planners can now build the control-plane graph through commands instead of hand-editing `.workctl/state.json`: `workctl intake draft-plan/approve-plan`, `workctl work create` with full graph flags, `workctl work update`, `workctl contract create`, and `workctl approval create`.

**Lifecycle/state-integrity hardening note, 2026-05-22:** `work update --status` now uses the explicit transition model and cannot reopen terminal work; `work create` rejects terminal statuses. `work next`, `work claim`, validation, and reconcile enforce that executable ready/active work has only `done` dependencies. Questions cannot newly block terminal work. Failed gates in `verifying` or `needs_review` deterministically return work to `implementing`. Approval creation and validation reject duplicate approval IDs, and validation checks questions that reference unknown work.

**Whole-product readiness note, 2026-05-22:** State locks now write owner metadata and automatically recover locks older than 30 minutes while preserving mutual exclusion for fresh locks. `work context --json` returns the agent context pack for the work item's role, including full relevant contracts, recent related events, decisions, dependency summaries, and prompt guidance. Immediate `contract.impacted` events include `change_event_id`, matching reconcile's dedupe key so `contract changed` followed by `reconcile` does not duplicate impacts for the same change/work pair.

**Final state-safety note, 2026-05-22:** Gate commands validate the target work item before execution, release the state lock while the external command runs, then reacquire the lock and merge the gate result into the latest state. `work next`, `work claim`, validation, and reconcile now treat ready or otherwise executable work with unresolved question or approval blockers as unavailable until those blockers resolve.

**Central lifecycle hardening note, 2026-05-22:** Work lifecycle predicates now live in a shared internal layer used by work, question, gate, reconcile, and validate paths. Generic `work update --status` cannot replace `work claim`, `work submit`, or `work complete`, cannot reopen terminal work, and cannot move work into executable states unless dependencies are done and explicit blockers are resolved. Completion also requires evidence and the latest required gate run to pass. Gate execution rejects pending, blocked, terminal, dependency-blocked, and blocker-blocked work before running commands. Approval answers are immutable, command path fields reject unsafe paths at write time, and validation catches duplicate question IDs plus invalid answered question or approval choices.

**Remaining invariant hardening note, 2026-05-22:** `work update` now treats `depends_on`, `blocked_by`, and `gates` as planner-time lifecycle requirements that can only be edited while work is `pending` or unclaimed `ready`; claimed, blocked, active, submitted, and done work cannot erase those requirements through generic updates. `work next` filters hand-edited ready work with unsafe file paths, question answers must match declared options, and validation catches invalid work kind or role values.

**Final update bypass hardening note, 2026-05-22:** `work update` rejects commands that combine lifecycle-critical list edits for `depends_on`, `blocked_by`, or `gates` with status moves into `ready`, `claimed`, `planning`, `implementing`, `verifying`, `needs_review`, or `done`, so requirements cannot be erased and made executable in a single update.

**Generic active-status hardening note, 2026-05-22:** Generic `work update --status` is now planner/control-plane only. It may set `pending`, `ready`, `blocked_on_question`, `blocked_on_approval`, `failed`, or `abandoned` when transition guards allow it, and rejects `claimed`, `planning`, `implementing`, `verifying`, `needs_review`, and `done` so active execution cannot bypass semantic ownership, submit, review, or completion commands.

**Tech Stack:** Go 1.24+, standard library only for product code, JSON state, JSONL event log, YAML-like config emitted as plain text but parsed through a minimal internal parser.

---

## File Structure

Create this project structure:

```text
go.mod
cmd/workctl/main.go
internal/cli/cli.go
internal/cli/output.go
internal/store/paths.go
internal/store/store.go
internal/store/lock.go
internal/state/types.go
internal/state/events.go
internal/state/transition.go
internal/initx/init.go
internal/protocol/templates.go
internal/intake/intake.go
internal/approval/approval.go
internal/question/question.go
internal/decision/decision.go
internal/work/work.go
internal/contextpack/contextpack.go
internal/contract/contract.go
internal/gate/gate.go
internal/validate/validate.go
internal/reconcile/reconcile.go
internal/testutil/testrepo.go
```

Tests:

```text
internal/cli/cli_test.go
internal/store/store_test.go
internal/state/transition_test.go
internal/initx/init_test.go
internal/intake/intake_test.go
internal/approval/approval_test.go
internal/question/question_test.go
internal/decision/decision_test.go
internal/work/work_test.go
internal/contextpack/contextpack_test.go
internal/contract/contract_test.go
internal/gate/gate_test.go
internal/validate/validate_test.go
internal/reconcile/reconcile_test.go
```

Generated by `workctl init`:

```text
.workctl/config.yaml
.workctl/state.json
.workctl/events.jsonl
.workctl/artifacts/
.workctl/approvals/
.workctl/questions/
.workctl/context-packs/
.workctl/logs/
.workctl/protocol/agent-protocol.md
.workctl/protocol/schemas/state.schema.json
.workctl/protocol/schemas/event.schema.json
.workctl/skills/coordinator.md
.workctl/skills/planner.md
.workctl/skills/worker.md
.workctl/skills/reviewer.md
.workctl/skills/scout.md
```

## Product Invariants

- `workctl` never launches model agents in this product scope.
- All state mutation happens through CLI/API code paths.
- `.workctl/state.json` stores current state.
- `.workctl/events.jsonl` stores append-only event history.
- Every mutation appends an event before saving the new state.
- Agents never ask humans directly except the coordinator role.
- Worker, planner, reviewer, and scout agents create structured questions.
- Scope approval and plan approval are explicit approval objects.
- Required gates must pass before work completion.
- Contracts with providers and consumers require integration coverage.
- TUI, hosted service, GitHub sync, model-provider integration, and multi-machine coordination are out of scope for this implementation plan.

---

### Task 1: Bootstrap Go Project And CLI Skeleton

**Files:**
- Create: `go.mod`
- Create: `cmd/workctl/main.go`
- Create: `internal/cli/cli.go`
- Create: `internal/cli/output.go`
- Test: `internal/cli/cli_test.go`

- [ ] **Step 1: Write CLI tests**

Create `internal/cli/cli_test.go`:

```go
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
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/cli
```

Expected: FAIL because `internal/cli` does not exist.

- [ ] **Step 3: Create module and CLI skeleton**

Create `go.mod`:

```go
module github.com/sphericalkat/workctl

go 1.24
```

Create `internal/cli/output.go`:

```go
package cli

import (
	"encoding/json"
	"fmt"
	"io"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeLine(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format+"\n", args...)
}
```

Create `internal/cli/cli.go`:

```go
package cli

import (
	"fmt"
	"io"
)

type Config struct {
	Args   []string
	Stdout io.Writer
	Stderr io.Writer
	Cwd    string
}

func Run(cfg Config) int {
	if cfg.Stdout == nil {
		cfg.Stdout = io.Discard
	}
	if cfg.Stderr == nil {
		cfg.Stderr = io.Discard
	}
	if len(cfg.Args) == 0 {
		printHelp(cfg.Stdout)
		return 0
	}
	switch cfg.Args[0] {
	case "help", "--help", "-h":
		printHelp(cfg.Stdout)
		return 0
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl: unknown command %q\n", cfg.Args[0])
		return 2
	}
}

func printHelp(w io.Writer) {
	writeLine(w, "workctl coordinates harness-managed agents with repo-local state.")
	writeLine(w, "")
	writeLine(w, "Commands:")
	writeLine(w, "  init")
	writeLine(w, "  status")
	writeLine(w, "  intake")
	writeLine(w, "  agent")
	writeLine(w, "  approval")
	writeLine(w, "  question")
	writeLine(w, "  decision")
	writeLine(w, "  work")
	writeLine(w, "  contract")
	writeLine(w, "  event")
	writeLine(w, "  gate")
	writeLine(w, "  validate")
	writeLine(w, "  reconcile")
}
```

Create `cmd/workctl/main.go`:

```go
package main

import (
	"os"

	"github.com/sphericalkat/workctl/internal/cli"
)

func main() {
	os.Exit(cli.Run(cli.Config{
		Args:   os.Args[1:],
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}
```

- [ ] **Step 4: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go.mod cmd/workctl/main.go internal/cli/cli.go internal/cli/output.go internal/cli/cli_test.go
git commit -m "feat: add workctl CLI skeleton"
```

---

### Task 2: Define State Model And Transitions

**Files:**
- Create: `internal/state/types.go`
- Create: `internal/state/events.go`
- Create: `internal/state/transition.go`
- Test: `internal/state/transition_test.go`

- [ ] **Step 1: Write transition tests**

Create `internal/state/transition_test.go`:

```go
package state

import "testing"

func TestCanTransitionAllowsWorkLifecycle(t *testing.T) {
	cases := []struct {
		from WorkStatus
		to   WorkStatus
	}{
		{WorkPending, WorkReady},
		{WorkReady, WorkClaimed},
		{WorkClaimed, WorkImplementing},
		{WorkImplementing, WorkVerifying},
		{WorkVerifying, WorkNeedsReview},
		{WorkNeedsReview, WorkDone},
	}
	for _, tc := range cases {
		if !CanTransition(tc.from, tc.to) {
			t.Fatalf("CanTransition(%q, %q) = false, want true", tc.from, tc.to)
		}
	}
}

func TestCanTransitionRejectsDoneToImplementing(t *testing.T) {
	if CanTransition(WorkDone, WorkImplementing) {
		t.Fatal("done work must not transition back to implementing")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/state
```

Expected: FAIL because `internal/state` does not exist.

- [ ] **Step 3: Implement state model**

Create `internal/state/types.go`:

```go
package state

type Role string

const (
	RoleCoordinator Role = "coordinator"
	RolePlanner     Role = "planner"
	RoleWorker      Role = "worker"
	RoleReviewer    Role = "reviewer"
	RoleScout       Role = "scout"
)

type WorkKind string

const (
	WorkResearch       WorkKind = "research"
	WorkSpec           WorkKind = "spec"
	WorkImplementation WorkKind = "implementation"
	WorkIntegration    WorkKind = "integration"
	WorkConformance    WorkKind = "conformance"
	WorkReview         WorkKind = "review"
	WorkScout          WorkKind = "scout"
	WorkCleanup        WorkKind = "cleanup"
)

type WorkStatus string

const (
	WorkPending           WorkStatus = "pending"
	WorkReady             WorkStatus = "ready"
	WorkClaimed           WorkStatus = "claimed"
	WorkPlanning          WorkStatus = "planning"
	WorkBlockedOnQuestion WorkStatus = "blocked_on_question"
	WorkBlockedOnApproval WorkStatus = "blocked_on_approval"
	WorkImplementing      WorkStatus = "implementing"
	WorkVerifying         WorkStatus = "verifying"
	WorkNeedsReview       WorkStatus = "needs_review"
	WorkDone              WorkStatus = "done"
	WorkFailed            WorkStatus = "failed"
	WorkAbandoned         WorkStatus = "abandoned"
)

type State struct {
	SchemaVersion string      `json:"schema_version"`
	Project       string      `json:"project"`
	InitializedAt string      `json:"initialized_at"`
	Config        StateConfig `json:"config"`
	Intake        Intake      `json:"intake"`
	Approvals     []Approval  `json:"approvals"`
	Questions     []Question  `json:"questions"`
	Decisions     []Decision  `json:"decisions"`
	Contracts     []Contract  `json:"contracts"`
	Work          []WorkItem  `json:"work"`
	Gates         []GateRun   `json:"gates"`
}

type StateConfig struct {
	TrackWorkctlDir bool `json:"track_workctl_dir"`
}

type Intake struct {
	ID          string   `json:"id"`
	Seed        string   `json:"seed"`
	Status      string   `json:"status"`
	Decisions   []string `json:"decisions"`
	ScopePath   string   `json:"scope_path"`
	PlanPath    string   `json:"plan_path"`
	StartedAt   string   `json:"started_at"`
	CompletedAt string   `json:"completed_at"`
}

type WorkItem struct {
	ID              string     `json:"id"`
	Kind            WorkKind   `json:"kind"`
	Title           string     `json:"title"`
	Status          WorkStatus `json:"status"`
	Role            Role       `json:"role"`
	DependsOn        []string   `json:"depends_on"`
	BlockedBy        []string   `json:"blocked_by"`
	ContextFiles     []string   `json:"context_files"`
	TargetFiles      []string   `json:"target_files"`
	TestFiles        []string   `json:"test_files"`
	AllowedWriteSet  []string   `json:"allowed_write_set"`
	Gates            []string   `json:"gates"`
	Consumes         []string   `json:"consumes"`
	Publishes        []string   `json:"publishes"`
	Evidence         []Evidence `json:"evidence"`
	ClaimedBy        string     `json:"claimed_by"`
	ClaimedAt        string     `json:"claimed_at"`
	ClaimTTLSeconds  int        `json:"claim_ttl_seconds"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
}

type Approval struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Status   string   `json:"status"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Artifact string   `json:"artifact"`
	Options  []string `json:"options"`
	Answer   string   `json:"answer"`
}

type Question struct {
	ID             string   `json:"id"`
	WorkID         string   `json:"work_id"`
	Kind           string   `json:"kind"`
	Status         string   `json:"status"`
	Prompt         string   `json:"prompt"`
	Recommendation string   `json:"recommendation"`
	Options        []string `json:"options"`
	Answer         string   `json:"answer"`
}

type Decision struct {
	ID        string `json:"id"`
	QuestionID string `json:"question_id"`
	Summary   string `json:"summary"`
	RecordedAt string `json:"recorded_at"`
}

type Contract struct {
	ID          string   `json:"id"`
	Provider    string   `json:"provider"`
	Consumers   []string `json:"consumers"`
	Summary     string   `json:"summary"`
	Invariants  []string `json:"invariants"`
	Examples    []string `json:"examples"`
	Verification string  `json:"verification"`
	OpenRisks   []string `json:"open_risks"`
}

type Evidence struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
}

type GateRun struct {
	ID          string `json:"id"`
	WorkID      string `json:"work_id"`
	Command     string `json:"command"`
	Dir         string `json:"dir"`
	StartedAt   string `json:"started_at"`
	FinishedAt  string `json:"finished_at"`
	ExitCode    int    `json:"exit_code"`
	OutputPath  string `json:"output_path"`
	Status      string `json:"status"`
}
```

Create `internal/state/events.go`:

```go
package state

type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Actor     string         `json:"actor"`
	WorkID    string         `json:"work_id,omitempty"`
	CreatedAt string         `json:"created_at"`
	Payload   map[string]any `json:"payload,omitempty"`
}
```

Create `internal/state/transition.go`:

```go
package state

var allowedTransitions = map[WorkStatus]map[WorkStatus]bool{
	WorkPending: {
		WorkReady:             true,
		WorkBlockedOnApproval: true,
		WorkBlockedOnQuestion: true,
		WorkAbandoned:         true,
	},
	WorkReady: {
		WorkClaimed:   true,
		WorkAbandoned: true,
	},
	WorkClaimed: {
		WorkPlanning:          true,
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
	WorkPlanning: {
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkBlockedOnApproval: true,
		WorkFailed:            true,
	},
	WorkBlockedOnQuestion: {
		WorkReady:        true,
		WorkClaimed:      true,
		WorkPlanning:     true,
		WorkImplementing: true,
		WorkFailed:       true,
	},
	WorkBlockedOnApproval: {
		WorkReady:        true,
		WorkClaimed:      true,
		WorkPlanning:     true,
		WorkImplementing: true,
		WorkFailed:       true,
	},
	WorkImplementing: {
		WorkVerifying:         true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
	WorkVerifying: {
		WorkNeedsReview: true,
		WorkDone:        true,
		WorkFailed:      true,
	},
	WorkNeedsReview: {
		WorkDone:              true,
		WorkImplementing:      true,
		WorkBlockedOnQuestion: true,
		WorkFailed:            true,
	},
	WorkFailed: {
		WorkReady:     true,
		WorkAbandoned: true,
	},
}

func CanTransition(from, to WorkStatus) bool {
	return allowedTransitions[from][to]
}
```

- [ ] **Step 4: Run tests**

Run:

```bash
go test ./internal/state
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/state/types.go internal/state/events.go internal/state/transition.go internal/state/transition_test.go
git commit -m "feat: define workctl state model"
```

---

### Task 3: Implement Repo-Local Store And Locking

**Files:**
- Create: `internal/store/paths.go`
- Create: `internal/store/store.go`
- Create: `internal/store/lock.go`
- Create: `internal/testutil/testrepo.go`
- Test: `internal/store/store_test.go`

- [ ] **Step 1: Write store tests**

Create `internal/store/store_test.go`:

```go
package store

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestSaveLoadState(t *testing.T) {
	root := testutil.TempRepo(t)
	s := New(root)
	want := state.State{SchemaVersion: "1.0.0", Project: "demo"}
	if err := s.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}
	if err := s.SaveState(want); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	got, err := s.LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if got.Project != want.Project {
		t.Fatalf("Project = %q, want %q", got.Project, want.Project)
	}
}

func TestAppendEventWritesJSONL(t *testing.T) {
	root := testutil.TempRepo(t)
	s := New(root)
	if err := s.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}
	err := s.AppendEvent(state.Event{ID: "evt-1", Type: "repo.initialized"})
	if err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	events, err := s.LoadEvents()
	if err != nil {
		t.Fatalf("LoadEvents() error = %v", err)
	}
	if len(events) != 1 || events[0].Type != "repo.initialized" {
		t.Fatalf("events = %#v", events)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/store
```

Expected: FAIL because store package does not exist.

- [ ] **Step 3: Implement test utility**

Create `internal/testutil/testrepo.go`:

```go
package testutil

import "testing"

func TempRepo(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}
```

- [ ] **Step 4: Implement store**

Create `internal/store/paths.go`:

```go
package store

import "path/filepath"

type Store struct {
	Root string
}

func New(root string) Store {
	return Store{Root: root}
}

func (s Store) WorkctlDir() string { return filepath.Join(s.Root, ".workctl") }
func (s Store) ConfigPath() string { return filepath.Join(s.WorkctlDir(), "config.yaml") }
func (s Store) StatePath() string  { return filepath.Join(s.WorkctlDir(), "state.json") }
func (s Store) EventsPath() string { return filepath.Join(s.WorkctlDir(), "events.jsonl") }
func (s Store) LockPath() string   { return filepath.Join(s.WorkctlDir(), "state.lock") }
```

Create `internal/store/store.go`:

```go
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sphericalkat/workctl/internal/state"
)

func (s Store) EnsureDirs() error {
	dirs := []string{
		s.WorkctlDir(),
		filepath.Join(s.WorkctlDir(), "artifacts"),
		filepath.Join(s.WorkctlDir(), "approvals"),
		filepath.Join(s.WorkctlDir(), "questions"),
		filepath.Join(s.WorkctlDir(), "context-packs"),
		filepath.Join(s.WorkctlDir(), "logs"),
		filepath.Join(s.WorkctlDir(), "protocol", "schemas"),
		filepath.Join(s.WorkctlDir(), "skills"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	return nil
}

func (s Store) LoadState() (state.State, error) {
	data, err := os.ReadFile(s.StatePath())
	if err != nil {
		return state.State{}, fmt.Errorf("reading state: %w", err)
	}
	var st state.State
	if err := json.Unmarshal(data, &st); err != nil {
		return state.State{}, fmt.Errorf("parsing state: %w", err)
	}
	return st, nil
}

func (s Store) SaveState(st state.State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state: %w", err)
	}
	data = append(data, '\n')
	tmp := s.StatePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("writing temp state: %w", err)
	}
	if err := os.Rename(tmp, s.StatePath()); err != nil {
		return fmt.Errorf("renaming state: %w", err)
	}
	return nil
}

func (s Store) AppendEvent(evt state.Event) error {
	f, err := os.OpenFile(s.EventsPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("opening events: %w", err)
	}
	defer f.Close()
	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshaling event: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("writing event: %w", err)
	}
	return nil
}

func (s Store) LoadEvents() ([]state.Event, error) {
	f, err := os.Open(s.EventsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("opening events: %w", err)
	}
	defer f.Close()
	var events []state.Event
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var evt state.Event
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			return nil, fmt.Errorf("parsing event: %w", err)
		}
		events = append(events, evt)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading events: %w", err)
	}
	return events, nil
}
```

Create `internal/store/lock.go`:

```go
package store

import (
	"errors"
	"fmt"
	"os"
)

type Lock struct {
	path string
}

func (s Store) TryLock() (*Lock, error) {
	f, err := os.OpenFile(s.LockPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("state is locked: %s", s.LockPath())
	}
	if err != nil {
		return nil, fmt.Errorf("creating lock: %w", err)
	}
	_ = f.Close()
	return &Lock{path: s.LockPath()}, nil
}

func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	return os.Remove(l.path)
}
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./internal/store ./internal/testutil
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/store internal/testutil
git commit -m "feat: add repo-local state store"
```

---

### Task 4: Implement `workctl init`

**Files:**
- Modify: `internal/cli/cli.go`
- Create: `internal/initx/init.go`
- Create: `internal/protocol/templates.go`
- Test: `internal/initx/init_test.go`
- Test: `internal/cli/cli_test.go`

- [ ] **Step 1: Add init tests**

Create `internal/initx/init_test.go`:

```go
package initx

import (
	"os"
	"path/filepath"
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
		filepath.Join(s.WorkctlDir(), "skills", "worker.md"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected %s to exist: %v", path, err)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/initx
```

Expected: FAIL because `internal/initx` does not exist.

- [ ] **Step 3: Implement protocol templates**

Create `internal/protocol/templates.go`:

```go
package protocol

const AgentProtocol = `# workctl Agent Protocol

Agents coordinate through workctl commands. Agents must not edit .workctl/state.json or .workctl/events.jsonl directly.

Roles:
- coordinator talks to the human
- planner creates scope-derived plans, contracts, and work graph entries
- worker implements bounded work
- reviewer checks submitted work
- scout probes integration and contract drift

Workers, planners, reviewers, and scouts create structured questions with workctl question create instead of asking the human directly.
`

var RoleSkills = map[string]string{
	"coordinator.md": `# workctl coordinator

You are the only role that talks to the human. Use workctl to record questions, answers, decisions, approvals, and status.
`,
	"planner.md": `# workctl planner

Create architecture maps, contracts, work items, gates, and integration coverage from approved scope.
`,
	"worker.md": `# workctl worker

Claim work, read the context pack, obey allowed write sets, create structured questions when blocked, run gates, and submit evidence.
`,
	"reviewer.md": `# workctl reviewer

Review submitted work against the work item, contracts, evidence, gates, and repository constraints.
`,
	"scout.md": `# workctl scout

Probe integration boundaries, raise risks, and create follow-up work for impacted contracts.
`,
}
`
```

- [ ] **Step 4: Implement init**

Create `internal/initx/init.go`:

```go
package initx

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sphericalkat/workctl/internal/protocol"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Options struct {
	TrackWorkctlDir bool
}

func Run(root string, opts Options) error {
	s := store.New(root)
	if err := s.EnsureDirs(); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	config := fmt.Sprintf("track_workctl_dir: %t\n", opts.TrackWorkctlDir)
	if err := os.WriteFile(s.ConfigPath(), []byte(config), 0644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}
	st := state.State{
		SchemaVersion: "1.0.0",
		Project:       filepath.Base(root),
		InitializedAt: now,
		Config: state.StateConfig{
			TrackWorkctlDir: opts.TrackWorkctlDir,
		},
	}
	if err := s.AppendEvent(state.Event{
		ID:        "evt-init",
		Type:      "repo.initialized",
		Actor:     "workctl",
		CreatedAt: now,
	}); err != nil {
		return err
	}
	if err := s.SaveState(st); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "protocol", "agent-protocol.md"), []byte(protocol.AgentProtocol), 0644); err != nil {
		return fmt.Errorf("writing protocol: %w", err)
	}
	for name, body := range protocol.RoleSkills {
		if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "skills", name), []byte(body), 0644); err != nil {
			return fmt.Errorf("writing skill %s: %w", name, err)
		}
	}
	return nil
}
```

- [ ] **Step 5: Wire CLI command**

Modify `internal/cli/cli.go` to dispatch `init`:

```go
case "init":
	root := cfg.Cwd
	if root == "" {
		root = "."
	}
	if err := initx.Run(root, initx.Options{TrackWorkctlDir: true}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl init: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Initialized workctl in %s", root)
	return 0
```

Add import:

```go
"github.com/sphericalkat/workctl/internal/initx"
```

- [ ] **Step 6: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/initx internal/protocol internal/cli
git commit -m "feat: initialize workctl repository state"
```

---

### Task 5: Implement Status, Events, And Decisions

**Files:**
- Modify: `internal/cli/cli.go`
- Create: `internal/decision/decision.go`
- Modify: `internal/state/types.go`
- Test: `internal/decision/decision_test.go`
- Test: `internal/cli/cli_test.go`

- [ ] **Step 1: Write decision tests**

Create `internal/decision/decision_test.go`:

```go
package decision

import (
	"testing"

	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/testutil"
)

func TestRecordDecisionPersistsStateAndEvent(t *testing.T) {
	root := testutil.TempRepo(t)
	if err := initx.Run(root, initx.Options{}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := Record(root, Input{ID: "d1", Summary: "Use repo-local state"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	if len(st.Decisions) != 1 {
		t.Fatalf("decisions length = %d, want 1", len(st.Decisions))
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/decision
```

Expected: FAIL because decision package does not exist.

- [ ] **Step 3: Implement decisions**

Create `internal/decision/decision.go`:

```go
package decision

import (
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Input struct {
	ID         string
	QuestionID string
	Summary    string
}

func Record(root string, in Input) error {
	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return err
	}
	defer lock.Close()
	st, err := s.LoadState()
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	st.Decisions = append(st.Decisions, state.Decision{
		ID:         in.ID,
		QuestionID: in.QuestionID,
		Summary:    in.Summary,
		RecordedAt: now,
	})
	if err := s.AppendEvent(state.Event{
		ID:        "evt-" + in.ID,
		Type:      "decision.recorded",
		Actor:     "workctl",
		CreatedAt: now,
		Payload: map[string]any{
			"decision_id": in.ID,
			"summary":     in.Summary,
		},
	}); err != nil {
		return err
	}
	return s.SaveState(st)
}
```

- [ ] **Step 4: Add status and event CLI**

Modify `internal/cli/cli.go`:

```go
case "status":
	return runStatus(cfg, cfg.Args[1:])
case "event":
	return runEvent(cfg, cfg.Args[1:])
case "decision":
	return runDecision(cfg, cfg.Args[1:])
```

Implement helper functions in `internal/cli/cli.go`:

```go
func runStatus(cfg Config, args []string) int {
	root := cfg.Cwd
	if root == "" {
		root = "."
	}
	st, err := store.New(root).LoadState()
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl status: %v\n", err)
		return 1
	}
	if len(args) > 0 && args[0] == "--json" {
		_ = writeJSON(cfg.Stdout, st)
		return 0
	}
	writeLine(cfg.Stdout, "Project: %s", st.Project)
	writeLine(cfg.Stdout, "Work items: %d", len(st.Work))
	writeLine(cfg.Stdout, "Questions: %d", len(st.Questions))
	writeLine(cfg.Stdout, "Approvals: %d", len(st.Approvals))
	return 0
}
```

Add imports:

```go
"github.com/sphericalkat/workctl/internal/decision"
"github.com/sphericalkat/workctl/internal/store"
```

For `event list`, load events and print JSON or human-readable rows. For `decision record`, accept `--id` and `--summary` flags.

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/decision internal/cli internal/state
git commit -m "feat: record decisions and status"
```

---

### Task 6: Implement Intake, Questions, And Approvals

**Files:**
- Create: `internal/intake/intake.go`
- Create: `internal/question/question.go`
- Create: `internal/approval/approval.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/intake/intake_test.go`
- Test: `internal/question/question_test.go`
- Test: `internal/approval/approval_test.go`

- [ ] **Step 1: Write tests**

Create tests that cover:

```go
func TestIntakeStartCreatesIntakeAndScopeApproval(t *testing.T)
func TestQuestionCreateBlocksWorkItem(t *testing.T)
func TestQuestionAnswerRecordsDecision(t *testing.T)
func TestApprovalAnswerRecordsApprovalChoice(t *testing.T)
```

Expected assertions:

- `intake.started` event exists.
- A pending `scope_approval` exists after drafting scope.
- Answering a question sets `Question.Status` to `answered`.
- Answering an approval sets `Approval.Status` to `answered`.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/intake ./internal/question ./internal/approval
```

Expected: FAIL because packages do not exist.

- [ ] **Step 3: Implement intake**

Create `internal/intake/intake.go` with functions:

```go
func Start(root string, seed string) error
func Status(root string) (state.Intake, error)
func DraftScope(root string, body string) (string, error)
func ApproveScope(root string) error
```

Behavior:

- `Start` initializes `State.Intake` with `Status: "questioning"`.
- `DraftScope` writes `.workctl/artifacts/scope.md`, sets `ScopePath`, and creates a pending approval with type `scope_approval`.
- `ApproveScope` answers the scope approval with `approve` and sets intake status to `scope_approved`.
- Every function appends an event.

- [ ] **Step 4: Implement questions**

Create `internal/question/question.go` with functions:

```go
func Create(root string, q state.Question) error
func List(root string) ([]state.Question, error)
func Answer(root string, id string, answer string) error
```

Behavior:

- `Create` appends a pending question.
- If `WorkID` is set, the work item moves to `blocked_on_question`.
- `Answer` marks the question answered and records a decision.
- Every function appends an event.

- [ ] **Step 5: Implement approvals**

Create `internal/approval/approval.go` with functions:

```go
func Create(root string, approval state.Approval) error
func List(root string) ([]state.Approval, error)
func Answer(root string, id string, choice string) error
```

Behavior:

- `Answer` validates `choice` is in `Options`.
- `Answer` marks approval answered.
- Every function appends an event.

- [ ] **Step 6: Wire CLI commands**

Add:

```text
workctl intake start "<seed>"
workctl intake status --json
workctl intake draft-scope --body-file <path>
workctl intake approve-scope
workctl intake draft-plan --body-file <path>
workctl intake approve-plan
workctl question list --json
workctl question create --work <id> --prompt <prompt> --kind <kind>
workctl question answer <id> --answer <answer>
workctl approval create --id <id> --type <type> --title <title> --option approve,reject
workctl approval list --json
workctl approval answer <id> <choice>
```

- [ ] **Step 7: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/intake internal/question internal/approval internal/cli
git commit -m "feat: manage intake questions and approvals"
```

---

### Task 7: Implement Work Items And Claims

**Files:**
- Create: `internal/work/work.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/work/work_test.go`

- [ ] **Step 1: Write work tests**

Create `internal/work/work_test.go` with tests:

```go
func TestCreateWorkItemPersistsPendingWork(t *testing.T)
func TestNextReturnsReadyWorkForRole(t *testing.T)
func TestClaimOnlyClaimsReadyWork(t *testing.T)
func TestSubmitMovesWorkToNeedsReview(t *testing.T)
func TestCompleteRequiresPassingGates(t *testing.T)
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/work
```

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement work package**

Create `internal/work/work.go` with functions:

```go
func Create(root string, item state.WorkItem) error
func Next(root string, role state.Role) ([]state.WorkItem, error)
func Claim(root string, id string, agent string) error
func Context(root string, id string) (state.WorkItem, error)
func Submit(root string, id string, evidence state.Evidence) error
func Complete(root string, id string) error
```

Behavior:

- `Create` validates id, kind, role, and status.
- `Next` returns ready work matching role.
- `Claim` only works for `ready` work.
- `Submit` appends evidence and moves to `needs_review`.
- `Update` rejects `done`; completion must go through `Complete`.
- `Complete` requires at least one evidence entry and required gates to have passing `GateRun` records.
- Every mutation appends an event.

- [ ] **Step 4: Wire CLI commands**

Add:

```text
workctl work create --id W001 --kind implementation --role worker --title "..." --depends-on W000 --context-file README.md --target-file internal/work/work.go --test-file internal/work/work_test.go --allowed-write internal/work/work.go --gate "go test ./internal/work" --consumes api:v1 --publishes api:v2 --claim-ttl 600
workctl work update W001 --status ready --blocked-by approval:a1
workctl work next --role worker --json
workctl work claim W001 --agent codex-worker-1
workctl work context W001 --json
workctl work submit W001 --evidence-type note --summary "..."
workctl work complete W001
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/work internal/cli
git commit -m "feat: manage work items and claims"
```

---

### Task 8: Implement Contracts And Integration Coverage

**Files:**
- Create: `internal/contract/contract.go`
- Modify: `internal/cli/cli.go`
- Modify: `internal/validate/validate.go`
- Test: `internal/contract/contract_test.go`
- Test: `internal/validate/validate_test.go`

- [ ] **Step 1: Write contract tests**

Create `internal/contract/contract_test.go`:

```go
func TestCreateContractPersistsContract(t *testing.T)
func TestImpactFindsConsumers(t *testing.T)
func TestContractChangeCreatesImpactedEvent(t *testing.T)
```

Create validation test:

```go
func TestValidateRequiresIntegrationCoverageForProviderConsumerContract(t *testing.T)
```

Expected: validation fails when a contract has provider and consumers but no `integration` work item consuming that contract.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/contract ./internal/validate
```

Expected: FAIL.

- [ ] **Step 3: Implement contracts**

Create `internal/contract/contract.go` with functions:

```go
func Create(root string, c state.Contract) error
func List(root string) ([]state.Contract, error)
func Impact(root string, contractID string) ([]state.WorkItem, error)
func MarkChanged(root string, contractID string, summary string) error
```

Behavior:

- `Impact` returns work items whose `Consumes` contains the contract id.
- `MarkChanged` appends `contract.changed` and `contract.impacted` events.

- [ ] **Step 4: Wire CLI commands**

Add:

```text
workctl contract create --id <contract-id> --provider W001 --consumer W002 --summary "..." --invariant "..." --example "..." --verification "..." --open-risk "..."
workctl contract list --json
workctl contract impact <contract-id> --json
workctl contract changed <contract-id> --summary "..."
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/contract internal/validate internal/cli
git commit -m "feat: track contracts and integration impact"
```

---

### Task 9: Implement Context Packs And Agent Prompts

**Files:**
- Create: `internal/contextpack/contextpack.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/contextpack/contextpack_test.go`

- [ ] **Step 1: Write context pack tests**

Create `internal/contextpack/contextpack_test.go`:

```go
func TestBuildWorkerContextPackIncludesWorkContractsAndCommands(t *testing.T)
func TestBuildCoordinatorPromptIncludesHumanQuestionRule(t *testing.T)
func TestBuildRejectsUnknownRole(t *testing.T)
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/contextpack
```

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement context packs**

Create `internal/contextpack/contextpack.go` with:

```go
type Pack struct {
	Role      state.Role       `json:"role"`
	Work      *state.WorkItem  `json:"work,omitempty"`
	Contracts []state.Contract `json:"contracts"`
	Decisions []state.Decision `json:"decisions"`
	Events    []state.Event    `json:"events"`
	Prompt    string           `json:"prompt"`
}

func Build(root string, role state.Role, workID string) (Pack, error)
```

Prompt rules:

- Coordinator prompt says it is the only role that talks to humans.
- Worker prompt says to claim/context/event/question/gate/submit through `workctl`.
- Reviewer prompt says to create follow-up work for contract drift.
- Scout prompt says to probe integration and create findings.

- [ ] **Step 4: Wire CLI command**

Add:

```text
workctl agent prompt --role coordinator
workctl agent prompt --role worker --work W001 --json
```

Human output prints prompt text. JSON output prints the full pack.

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/contextpack internal/cli
git commit -m "feat: generate agent context packs"
```

---

### Task 10: Implement Gate Execution

**Files:**
- Create: `internal/gate/gate.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/gate/gate_test.go`

- [ ] **Step 1: Write gate tests**

Create `internal/gate/gate_test.go`:

```go
func TestRunGateRecordsPassingCommand(t *testing.T)
func TestRunGateRecordsFailingCommand(t *testing.T)
func TestRunGateWritesLogFile(t *testing.T)
```

Use portable commands:

```go
Command: "go"
Args: []string{"version"}
```

and for failure:

```go
Command: "go"
Args: []string{"env", "WORKCTL_DOES_NOT_EXIST"}
```

If the second command exits 0 on the local Go version, use the test binary helper pattern instead of shell-specific commands.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/gate
```

Expected: FAIL because package does not exist.

- [ ] **Step 3: Implement gates**

Create `internal/gate/gate.go`:

```go
package gate

type Command struct {
	Name string
	Args []string
	Dir  string
}

func Run(root string, workID string, cmd Command) (state.GateRun, error)
```

Behavior:

- Executes command with `exec.Command`.
- Captures stdout/stderr into `.workctl/logs/gate-<work-id>-<timestamp>.log`.
- Records a `GateRun`.
- Appends `gate.passed` or `gate.failed`.
- Saves state after appending the gate event.

- [ ] **Step 4: Wire CLI command**

Add:

```text
workctl gate run W001 -- go test ./...
```

Everything after `--` is the command.

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/gate internal/cli
git commit -m "feat: run and record work gates"
```

---

### Task 11: Implement Validation

**Files:**
- Create: `internal/validate/validate.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/validate/validate_test.go`

- [ ] **Step 1: Write validation tests**

Create tests:

```go
func TestValidatePassesInitializedEmptyState(t *testing.T)
func TestValidateFailsUnknownWorkDependency(t *testing.T)
func TestValidateFailsWorkCycle(t *testing.T)
func TestValidateFailsMissingContextFile(t *testing.T)
func TestValidateFailsMissingIntegrationCoverage(t *testing.T)
func TestValidateFailsInvalidTransitionRecordedInState(t *testing.T)
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/validate
```

Expected: FAIL.

- [ ] **Step 3: Implement validation**

Create `internal/validate/validate.go`:

```go
type Finding struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	WorkID   string `json:"work_id,omitempty"`
}

type Result struct {
	OK       bool      `json:"ok"`
	Findings []Finding `json:"findings"`
}

func Run(root string) (Result, error)
```

Checks:

- `.workctl/state.json` loads.
- Work ids are unique.
- Work dependencies reference known ids.
- Work DAG is acyclic.
- Context files exist.
- Target parent directories exist when target files are declared.
- Contract ids are unique.
- Consumed and published contract ids resolve.
- Provider/consumer contracts have integration coverage.
- Required approvals exist for drafted scope and plan states.

- [ ] **Step 4: Wire CLI command**

Add:

```text
workctl validate
workctl validate --json
```

Exit code:

- `0` if validation OK
- `1` if validation findings include errors
- `2` for invocation or load errors

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/validate internal/cli
git commit -m "feat: validate workctl state"
```

---

### Task 12: Implement Reconcile

**Files:**
- Create: `internal/reconcile/reconcile.go`
- Modify: `internal/cli/cli.go`
- Test: `internal/reconcile/reconcile_test.go`

- [ ] **Step 1: Write reconcile tests**

Create tests:

```go
func TestReconcileMarksDependencyFreePendingWorkReady(t *testing.T)
func TestReconcileLeavesDependentWorkPendingUntilDepsDone(t *testing.T)
func TestReconcileSweepsExpiredClaims(t *testing.T)
func TestReconcileMarksContractConsumersImpacted(t *testing.T)
```

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/reconcile
```

Expected: FAIL.

- [ ] **Step 3: Implement reconcile**

Create `internal/reconcile/reconcile.go`:

```go
type Summary struct {
	Ready       int      `json:"ready"`
	SweptClaims []string `json:"swept_claims"`
	Impacted    []string `json:"impacted"`
}

func Run(root string) (Summary, error)
```

Behavior:

- Pending work becomes ready when all dependencies are done and blockers are empty.
- Claimed work with expired TTL returns to ready and clears claim fields.
- Contract change events produce impacted work summaries.
- Appends `reconcile.completed`.
- Does not launch agents.

- [ ] **Step 4: Wire CLI command**

Add:

```text
workctl reconcile
workctl reconcile --json
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/reconcile internal/cli
git commit -m "feat: reconcile derived work state"
```

---

### Task 13: Complete Protocol Artifacts And Schemas

**Files:**
- Modify: `internal/protocol/templates.go`
- Test: `internal/initx/init_test.go`

- [ ] **Step 1: Add protocol artifact tests**

Extend `internal/initx/init_test.go` to assert:

```go
agent-protocol.md contains "State mutation"
state.schema.json exists
event.schema.json exists
coordinator.md contains "only role that talks to the human"
worker.md contains "Do not ask the human directly"
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/initx
```

Expected: FAIL because schemas and detailed skill content are not complete.

- [ ] **Step 3: Expand templates**

Update `internal/protocol/templates.go` to include:

- `StateSchema`
- `EventSchema`
- full agent protocol with command contracts
- coordinator skill
- planner skill
- worker skill
- reviewer skill
- scout skill

The worker skill must include:

```text
1. Run workctl work context <id> --json.
2. Read required context files.
3. Do not edit files outside allowed_write_set.
4. Create structured questions with workctl question create.
5. Run gates with workctl gate run.
6. Submit evidence with workctl work submit.
7. Do not mark work complete unless workctl allows it.
```

- [ ] **Step 4: Update init to write schemas**

`initx.Run` writes:

```text
.workctl/protocol/schemas/state.schema.json
.workctl/protocol/schemas/event.schema.json
```

- [ ] **Step 5: Run tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/protocol internal/initx
git commit -m "docs: install workctl agent protocol"
```

---

### Task 14: End-To-End CLI Acceptance Tests

**Files:**
- Create: `internal/cli/acceptance_test.go`

- [ ] **Step 1: Write acceptance test**

Create `internal/cli/acceptance_test.go`:

```go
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
```

- [ ] **Step 2: Run acceptance test**

Run:

```bash
go test ./internal/cli -run TestCLIEndToEndCoordinatorWorkerFlow -v
```

Expected: PASS.

- [ ] **Step 3: Run full test suite**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/cli/acceptance_test.go
git commit -m "test: cover end-to-end workctl flow"
```

---

### Task 15: Final Verification And Documentation

**Files:**
- Create: `README.md`
- Create: `docs/agent-protocol.md`
- Modify: `docs/superpowers/plans/2026-05-22-workctl-implementation.md`

- [x] **Step 1: Write README**

Create `README.md`:

```markdown
# workctl

`workctl` is a repo-local coordination control plane for harness-managed coding agents.

External tools such as Codex or Claude Code launch agents. `workctl` stores the shared state those agents use: intake, approvals, questions, decisions, work items, contracts, context packs, gates, events, and evidence.

## Quick Start

```bash
workctl init
workctl intake start "build the thing"
workctl agent prompt --role coordinator
```

Agents must use `workctl` commands to mutate state. They must not edit `.workctl/state.json` or `.workctl/events.jsonl` directly.
```

- [x] **Step 2: Write public protocol doc**

Create `docs/agent-protocol.md` by copying the generated protocol content into a repository-visible document for humans.

- [x] **Step 3: Run verification**

Run:

```bash
go test ./...
go test -race ./...
go run ./cmd/workctl --help
```

Expected:

- `go test ./...`: PASS
- `go test -race ./...`: PASS
- `go run ./cmd/workctl --help`: prints help and exits 0

Verified on 2026-05-22:

- `go test ./...`: PASS
- `go test -race ./...`: PASS
- `go run ./cmd/workctl --help`: printed help and exited 0

- [x] **Step 4: Commit docs**

```bash
git add README.md docs/agent-protocol.md docs/superpowers/plans/2026-05-22-workctl-implementation.md
git commit -m "docs: document workctl usage and protocol"
```

---

## Final Acceptance Criteria

The implementation is complete when all of these are true:

- `workctl init` creates the complete `.workctl/` tree.
- `workctl status --json` returns parseable state.
- `workctl intake start`, `draft-scope`, `approve-scope`, `draft-plan`, and `approve-plan` work.
- `workctl approval create/list/answer` work.
- `workctl question create/list/answer` work.
- `workctl decision record/list` work.
- `workctl work create/update/next/claim/context/submit/complete` work.
- `workctl agent prompt` generates role-specific context packs.
- `workctl contract create/list/impact/changed` work.
- `workctl gate run` executes commands and records output.
- `workctl validate` catches DAG, missing artifact, contract, and integration coverage errors.
- `workctl reconcile` updates ready work, stale claims, and impacted consumers.
- The product does not launch model agents.
- Product code uses only the Go standard library.
- `go test ./...` passes.
- `go test -race ./...` passes.

## Self-Review

This plan targets the full approved CLI control-plane product, not a proof of concept. It intentionally excludes model launching and TUI work because those are outside the approved product boundary. Each task has concrete files, tests, verification commands, and commit points. The contracts and integration-coverage tasks directly address the aria2go failure mode where local ticket correctness did not guarantee boundary wiring correctness.
