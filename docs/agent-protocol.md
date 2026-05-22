# workctl Agent Protocol

This document describes the command protocol that agents and harnesses use when coordinating through `workctl`.

`workctl` is a local CLI control plane. It owns durable repository state, event history, protocol artifacts, context packs, approvals, questions, work items, contracts, gates, validation, and reconcile behavior. External harnesses own agent launch, model selection, sandboxing, cancellation, and parallelism.

## Roles

`coordinator`

The only role that talks to the human. The coordinator turns structured questions into human-facing prompts, records answers and approvals, and summarizes project status.

`planner`

Turns approved scope into plans, contracts, work graph entries, dependencies, context requirements, and gates. The planner creates structured questions when scope or architecture is ambiguous.

`worker`

Implements bounded work from a context pack. A worker claims work, reads required context, stays inside the allowed write set, runs gates, records evidence, and submits work for review.

`reviewer`

Checks submitted work against the work item, contracts, evidence, gates, and repository constraints. A reviewer can approve, reject, or create follow-up questions or work.

`scout`

Probes integration boundaries and contract drift. A scout records risks, impacted consumers, and follow-up work before cross-boundary issues become implementation failures.

Workers, planners, reviewers, and scouts create structured questions with `workctl question create`. They do not ask the human directly.

## Command Protocol

State-changing commands append the corresponding event before saving the updated state. Agent-facing commands that need machine parsing should use `--json` when available.

Core commands:

```text
workctl init [--track|--ignore]
workctl status [--json]
workctl event add --type <type> [--summary <summary>] [--work <work-id>] [--payload <key=value>]... [--json]
workctl event list [--json]
workctl validate [--json]
workctl reconcile [--json]
```

Intake commands:

```text
workctl intake start "<seed>"
workctl intake status [--json]
workctl intake draft-scope --body-file <path>
workctl intake approve-scope
workctl intake draft-plan --body-file <path>
workctl intake approve-plan
```

Agent and context commands:

```text
workctl agent prompt --role <role> [--work <work-id>] [--json]
workctl work context <work-id> [--json]
```

Question, approval, and decision commands:

```text
workctl question create [--work <work-id>] --kind <kind> --prompt <prompt>
workctl question list [--json]
workctl question answer <question-id> --answer <answer>
workctl approval create [--id <id>] --type <type> --title <title> [--summary <summary>] [--artifact <path>] [--option <choice>]...
workctl approval list [--json]
workctl approval answer <approval-id> <choice>
workctl decision record --id <id> --summary <summary> [--question-id <question-id>]
workctl decision list [--json]
```

Work commands:

```text
workctl work create --id <id> --kind <kind> --role <role> --title <title> [--status <status>] [--depends-on <id>]... [--blocked-by <blocker>]... [--context-file <path>]... [--target-file <path>]... [--test-file <path>]... [--allowed-write <path>]... [--gate <command>]... [--consumes <contract-id>]... [--publishes <contract-id>]... [--claim-ttl <seconds>]
workctl work update <work-id> [--status <status>] [--title <title>] [--kind <kind>] [--role <role>] [--depends-on <id>]... [--blocked-by <blocker>]... [--context-file <path>]... [--target-file <path>]... [--test-file <path>]... [--allowed-write <path>]... [--gate <command>]... [--consumes <contract-id>]... [--publishes <contract-id>]... [--claim-ttl <seconds>]
workctl work next --role <role> [--json]
workctl work claim <work-id> --agent <agent-id>
workctl work submit <work-id> --evidence-type <type> [--summary <summary>] [--path <path>]
workctl work complete <work-id>
```

`workctl work update --status done` is not a valid completion path. Mark work `done` only with `workctl work complete <work-id>`, after evidence has been submitted, dependencies are done, blockers are resolved, and the latest run for each required gate is passing.

Contract and gate commands:

```text
workctl contract create --id <id> --provider <work-id> --summary <summary> [--consumer <work-id>]... [--invariant <text>]... [--example <text>]... [--verification <command-or-path>] [--open-risk <text>]...
workctl contract list [--json]
workctl contract impact <contract-id> [--json]
workctl contract changed <contract-id> --summary <summary>
workctl gate run <work-id> -- <command> [args...]
```

## State Mutation Rules

All durable state changes must go through `workctl` commands. Agents may read protocol artifacts, context packs, gate logs, and generated evidence files, but they must not hand-edit `.workctl/state.json` or `.workctl/events.jsonl`.

Repeated list flags also accept comma-separated values where practical. For example, `--depends-on W001,W002` and repeated `--depends-on W001 --depends-on W002` produce the same ordered list.

`.workctl/state.json` is the current snapshot. `.workctl/events.jsonl` is append-only history owned by `workctl`.

Mutating commands acquire `.workctl/state.lock`. The lock records owner metadata including PID and creation time. Fresh locks preserve normal mutual exclusion; locks older than 30 minutes are considered stale and recovered automatically.

The normal mutation sequence is:

1. Load current state.
2. Validate the requested transition.
3. Append an event.
4. Save the new state.

If a command fails, agents should report the failure or create a structured question instead of bypassing the protocol.

## Questions And Approvals

A question asks for human input needed to proceed. Non-coordinator roles create questions with `workctl question create`; the coordinator presents them to the human and records answers with `workctl question answer` or `workctl decision record --question-id`.

When a question blocks a work item, the blocker entry uses `question:<question-id>`. Approval blockers use `approval:<approval-id>`. Unprefixed blockers are work-item IDs.

Questions cannot block terminal work. If the referenced work item is `done`, `failed`, or `abandoned`, create follow-up work instead of attaching a blocking question to the terminal item.

An approval gates a transition or exceptional action. Scope approval and plan approval are explicit approval objects in the protocol. Approval answers are immutable once recorded; create a new approval if the decision changes. Required gates must pass before work completion.

Approval choices are exact strings. Use `approve` for approvals that define that option; `approved` is a different value and is rejected unless explicitly listed as an option.

A decision records a durable answer, policy, or constraint. Decisions should be included in relevant context packs so later agents do not need to ask the same question again.

## Events

`workctl event add` records agent-visible narrative or audit events. Event IDs and timestamps are generated by `workctl`; callers provide the event type and either a summary or payload values.

## Work Items

Work items describe bounded units of agent work. A work item can include:

- id
- kind
- title
- status
- role
- dependencies
- blockers
- context files
- target files
- test files
- allowed write set
- gates
- consumed contracts
- published contracts
- related questions
- evidence
- claim metadata
- timestamps

Workers should run `workctl work context <work-id> --json` before editing. The returned context is the source of truth for required reading, allowed writes, gates, and contract obligations.

`work context --json` returns the same agent context pack shape used for role prompts: role, work item, relevant full contract records, all decisions, recent related events, dependency summaries with current statuses, and prompt guidance for the work item's role. Non-JSON output remains a compact `id status title` summary.

Planners should create the graph through `workctl work create`, `workctl work update`, `workctl contract create`, and `workctl approval create`. `work update` replaces list fields only when the corresponding flag is present, so omitted fields are left unchanged. Lifecycle-critical lists, including `depends_on`, `blocked_by`, and `gates`, are planner-time fields and can be edited only while work is `pending` or unclaimed `ready`; those edits cannot be combined with `--status ready`, `--status claimed`, `--status planning`, `--status implementing`, `--status verifying`, `--status needs_review`, or `--status done`. Once work is claimed, blocked, active, submitted, or done, use follow-up work, questions, approvals, gates, submit, and complete instead of erasing those requirements.

Status changes use a centralized lifecycle model. Generic `work update --status` is planner/control-plane only: it may set `pending`, `ready`, `blocked_on_question`, `blocked_on_approval`, `failed`, or `abandoned` when transition guards allow it. It cannot set `claimed`, `planning`, `implementing`, `verifying`, `needs_review`, or `done`; use semantic commands for claim, execution ownership, submit, review movement, and complete. Generic updates cannot reopen terminal work, and terminal statuses are rejected at work creation time.

Executable states require done dependencies and resolved blockers. This applies to `ready`, claimed or active work, submitted work, gate execution, completion, validation, and reconcile. A blocked status without explicit `BlockedBy` entries is invalid and reconcile will not promote it to `ready` because of unrelated global questions or approvals.

`work next` only returns ready work whose dependencies are all `done`, whose blockers are resolved, and whose work file paths are repo-local. `work claim` applies the same dependency and blocker checks before assigning an agent.

File path fields in state are repository-local paths. Absolute paths and `..` escapes are rejected when commands receive context files, target files, test files, allowed write sets, evidence paths, and approval artifacts. Validation also checks intake artifacts, gate output paths, and path-like contract examples or verification entries. Active work items with overlapping non-empty allowed write sets are invalid unless they are the same work item.

## Contracts

Contracts describe important provider and consumer boundaries. A contract records the behavior summary, invariants, examples, verification strategy, consumers, providers, and open risks.

When a provider changes a contract, `workctl contract changed` records the change and immediately emits `contract.impacted` events for current consumers. Impact events include `change_event_id`, `contract_id`, and `work_id` so later reconcile runs do not emit duplicates for the same contract change and work pair. `workctl contract impact` identifies work items or consumers that may need review, scout, or integration work.

Validation should fail when meaningful provider and consumer relationships lack integration coverage.

## Gates

Gates are verification commands attached to work. `workctl gate run <work-id> -- <command> [args...]` executes a command and records the result. The work ID must exist before the command runs. Gate commands do not hold the state lock while the external command executes; the result is merged into the latest state under the lock after the command finishes.

A gate record includes the command, exit code, status, and captured output or log reference. Required gates must pass before work completion. If a required gate has multiple runs, the latest matching run is authoritative; a newer failed run invalidates completion even if an older run passed.

`workctl gate run` rejects pending, blocked, terminal, dependency-blocked, or blocker-blocked work before executing the command. It can run for executable work such as `ready`, `claimed`, `implementing`, `verifying`, and `needs_review`.

When a gate fails while work is `verifying` or `needs_review`, the work item moves back to `implementing` so the next action is deterministic and repair-oriented. A failed gate never marks work `done`.

## Validation

`workctl validate` checks state and graph invariants, including dependencies, incomplete dependencies or unresolved blockers on executable and done work, typed blockers, question work references, repo-local path fields, gate work references, allowed write set conflicts, contract references, integration coverage, required scope and plan approvals, duplicate identifiers, duplicate question and approval IDs, invalid work kind or role, invalid answered question or approval choices, invalid statuses, completed work evidence, latest completed work required gates, and dependency cycles.

Agents should run validation before submitting or completing meaningful work. If validation fails, fix the issue through normal commands or create a structured question when human direction is required.

## Reconcile

`workctl reconcile` updates derived state and reports drift. It can compute ready work, demote ready work whose dependencies are no longer done or whose blockers remain unresolved, sweep stale claims, and identify impacted consumers after contract changes. It only promotes blocked work when the work item has explicit blockers and every blocker has resolved.

Reconcile does not launch agents, approve work, bypass gates, or override required human decisions.

## Storage

`workctl init` creates the repository control plane under `.workctl/`:

```text
.workctl/config.yaml
.workctl/state.json
.workctl/events.jsonl
.workctl/artifacts/
.workctl/approvals/
.workctl/questions/
.workctl/context-packs/
.workctl/logs/
.workctl/protocol/
.workctl/skills/
```

The generated protocol file and role skills under `.workctl/` are operational artifacts for agents. This document is the repository-visible human reference.
