# workctl

`workctl` is a repo-local coordination control plane for harness-managed coding agents.

External tools such as Codex or Claude Code launch agents. `workctl` stores the shared state those agents use: intake, approvals, questions, decisions, work items, contracts, context packs, gates, events, and evidence.

`workctl` does not launch model agents, provide a TUI, or sync with GitHub. It gives agents a durable command protocol and repository-local state under `.workctl/`.

## Quick Start

From this repository:

```bash
go run ./cmd/workctl init
go run ./cmd/workctl intake start "build the thing"
go run ./cmd/workctl agent prompt --role coordinator
```

After installing or placing the binary on `PATH`, use `workctl` instead of `go run ./cmd/workctl`.

By default, `workctl init` leaves `.workctl/` tracked by Git. Use `workctl init --ignore` to add `.workctl/` to `.gitignore`, or `workctl init --track` to remove that ignore entry.

Agents must use `workctl` commands to mutate state. They must not edit `.workctl/state.json` or `.workctl/events.jsonl` directly.

Mutating commands hold a repo-local `.workctl/state.lock` with owner metadata. Fresh locks preserve mutual exclusion; locks older than 30 minutes are treated as stale and recovered automatically so an interrupted process does not permanently block the repo.

State file paths are repo-local. Commands reject unsafe path inputs for work file fields, evidence, and approval artifacts before saving state. Validation also rejects absolute paths, `..` escapes, gate records for unknown work, invalid work kind or role, duplicate question or approval IDs, invalid answered choices, questions that reference unknown work, executable or done work with incomplete dependencies or unresolved blockers, and active work items with overlapping allowed write sets. Question and approval blockers are stored as `question:<id>` and `approval:<id>`; unprefixed blockers are work item IDs.

## Common Commands

```bash
workctl status
workctl status --json
workctl event add --type review.note --summary "Reviewed focused feedback"
workctl event list
workctl event list --json
workctl validate
workctl reconcile
```

Intake:

```bash
workctl intake start "seed request"
workctl intake status --json
workctl intake draft-scope --body-file scope.md
workctl intake approve-scope
workctl intake draft-plan --body-file plan.md
workctl intake approve-plan
```

Agent prompts and context:

```bash
workctl agent prompt --role coordinator
workctl agent prompt --role worker --work work-001 --json
workctl work context work-001 --json
```

Questions, approvals, and decisions:

```bash
workctl question create --work work-001 --kind scope --prompt "Which path should this use?"
workctl question list --json
workctl question answer question-001 --answer "Use the existing path."
workctl approval create --id approval-001 --type plan_approval --title "Approve plan" --artifact .workctl/artifacts/plan.md --option approve,reject
workctl approval list --json
workctl approval answer approval-001 approve
workctl decision record --id decision-001 --summary "Use repo-local state only."
workctl decision list --json
```

Work, contracts, and gates:

```bash
workctl work create --id work-001 --kind implementation --role worker --title "Implement feature" \
  --status pending \
  --depends-on work-000 \
  --context-file docs/agent-protocol.md \
  --target-file internal/work/work.go \
  --test-file internal/work/work_test.go \
  --allowed-write internal/work/work.go,internal/work/work_test.go \
  --gate "go test ./internal/work" \
  --consumes contract-000 \
  --publishes contract-001 \
  --claim-ttl 600
workctl work update work-001 --status ready --blocked-by approval:approval-001
workctl work next --role worker --json
workctl work claim work-001 --agent agent-001
workctl gate run work-001 -- go test ./...
workctl work submit work-001 --evidence-type test --summary "go test ./... passed"
workctl work complete work-001
workctl contract create --id contract-001 --provider work-001 --consumer work-002 --summary "Feature contract" --invariant "Output is stable" --example "example input" --verification "go test ./..." --open-risk "Consumer coverage pending"
workctl contract list --json
workctl contract impact contract-001 --json
workctl contract changed contract-001 --summary "Provider behavior changed"
```

`workctl work context <id> --json` returns the agent context pack for the work item role, including the work item, relevant contract records, dependency summaries, recent related events, decisions, and role prompt guidance. Non-JSON output stays a compact human summary.

Use semantic lifecycle commands for lifecycle edges: `work claim` enters `claimed`, `work submit` enters `needs_review`, and `work complete` enters `done`. Generic `work update --status` is planner/control-plane only: it may set `pending`, `ready`, `blocked_on_question`, `blocked_on_approval`, `failed`, or `abandoned` when transition guards allow it, but it cannot set `claimed`, `planning`, `implementing`, `verifying`, `needs_review`, or `done`. Executable states require done dependencies and resolved explicit blockers. Lifecycle-critical fields such as `depends_on`, `blocked_by`, and `gates` are planner-time fields; `work update` can edit them only while work is still `pending` or unclaimed `ready`, and those edits cannot be combined with a status move into executable, review, or done states.

`work complete` requires submitted evidence, done dependencies, no unresolved blockers, and the latest run for every required gate to be passing. An older passing gate does not override a newer failed required gate. `gate run` only runs for executable work and rejects pending, blocked, and terminal work before executing the command.

## Protocol

The human-readable protocol is in [docs/agent-protocol.md](docs/agent-protocol.md). `workctl init` also writes protocol and role files under `.workctl/protocol/` and `.workctl/skills/`.

## Development

Run the full verification suite:

```bash
go test ./...
go test -race ./...
go run ./cmd/workctl --help
```
