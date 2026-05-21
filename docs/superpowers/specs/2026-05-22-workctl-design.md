# workctl Design Spec

## Goal

Build `workctl`, a Go CLI that provides a repo-local coordination control plane for autonomous agents managed by external harnesses such as Codex, Claude Code, CI, or future agent runtimes.

`workctl` should make agent-led work repeatable: intake, questions, approvals, planning, work graph management, context packs, contracts, integration checks, evidence, and verification gates all live in durable repo-local state. The model harness launches and supervises agents; `workctl` supplies the shared protocol those agents use.

## Product Boundary

`workctl` is not a model harness and does not launch model agents in the first build.

`workctl` owns:

- repo initialization
- role instructions and protocol docs
- intake state
- user questions, answers, decisions, and approvals
- scope and plan artifacts
- work graph state
- context packs
- claims and stale claim sweeping
- contracts, assumptions, impact analysis, and integration coverage
- events and evidence
- gate execution and result recording
- validation and status reporting

The external harness owns:

- starting coordinator, planner, worker, reviewer, and scout agents
- model selection
- subagent lifecycle
- sandboxing and approvals
- cancellation
- parallelism
- passing `workctl agent prompt` output into agents

This split avoids building a weaker process runner than the existing model harnesses while still giving agents durable shared state.

## Bootstrapping

`workctl init` prepares a repository for coordinated agent work.

It creates:

```text
.workctl/
  config.yaml
  state.json
  events.jsonl
  artifacts/
  approvals/
  questions/
  context-packs/
  logs/
  protocol/
    agent-protocol.md
    schemas/
  skills/
    coordinator.md
    planner.md
    worker.md
    reviewer.md
    scout.md
```

The user chooses whether `.workctl/` should be checked into version control. `workctl init` records the choice and can optionally update `.gitignore`.

`workctl init` also offers to patch repository instruction files such as `AGENTS.md` or `CLAUDE.md`. The inserted block must be small and stable:

```markdown
## workctl Coordination

This repository uses `workctl` for agent-led planning and execution.

- Run `workctl status --json` before starting project work.
- Do not edit `.workctl/state.json` or `.workctl/events.jsonl` directly.
- Use `workctl` for claims, questions, approvals, events, gates, and completion.
- Worker, reviewer, planner, and scout agents must not ask the human directly.
- Create structured user questions with `workctl question create`.
- Follow the role prompt from `workctl agent prompt --role <role>`.
```

## Agent Roles

`coordinator`

The only role that talks to the human. It drives intake, asks focused questions, presents approvals, records answers, requests harness-managed subagents, and summarizes status.

`planner`

Turns approved scope into architecture maps, contracts, work graphs, integration coverage, and verification gates.

`worker`

Implements bounded work items. It must read the generated context pack, obey the allowed write set, record events, create structured questions when blocked, run gates, and submit evidence.

`reviewer`

Checks worker output against the work item, contracts, evidence, gates, and repository constraints. It can approve, reject, or create follow-up work.

`scout`

Looks for integration drift and cross-contract issues. It runs probes, records risks, and creates integration or review follow-ups.

## Agent Protocol

`workctl` ships `protocol/agent-protocol.md` and role-specific skill files. The protocol defines:

- legal states and state transitions
- command contracts
- JSON schemas
- allowed mutation rules
- role responsibilities
- question and approval behavior
- event types
- evidence rules
- gate execution behavior
- failure and retry behavior

Agents mutate work state only through commands. Direct edits to `.workctl/state.json` or `.workctl/events.jsonl` are invalid.

Important commands include:

```text
workctl status --json
workctl init
workctl intake start "<seed>"
workctl intake status --json
workctl intake question next --json
workctl intake answer <question-id>
workctl intake draft-scope
workctl intake approve-scope
workctl agent prompt --role coordinator
workctl agent prompt --role planner
workctl agent prompt --role worker --work <work-id>
workctl approval list --json
workctl approval answer <approval-id> <choice>
workctl question list --json
workctl question create --work <work-id>
workctl question answer <question-id>
workctl decision record
workctl work create
workctl work next --role worker --json
workctl work claim <work-id> --agent <agent-id>
workctl work context <work-id> --json
workctl work submit <work-id>
workctl work complete <work-id>
workctl contract list --json
workctl contract impact <contract-id> --json
workctl event add
workctl event list --json
workctl gate run <work-id>
workctl validate
workctl reconcile
```

`--json` output is required for agent-facing commands where structured parsing matters.

## Intake Flow

Intake is agent-led. The human starts with a vague seed idea, and the coordinator agent refines it.

Flow:

```text
seed idea
-> inspect repo/context
-> infer initial ambiguity
-> ask focused human questions
-> record decisions
-> draft scope
-> request scope approval
```

The human does not need to write the scope manually. The coordinator asks only questions that materially affect scope, policy, architecture, or success criteria.

Bad intake questions are implementation trivia such as file names or serialization format before the product boundary is clear.

Good intake questions ask about autonomy boundaries, storage, approval policy, done criteria, external systems, and whether agents may create follow-up work.

## Planning Flow

After approved scope, a planner agent produces:

- architecture map
- module/component list
- contracts
- work graph
- integration coverage
- initial gates
- open risks
- plan approval request

Planning is not complete until `workctl validate` passes the generated graph and the human approves the plan artifact.

## Work Graph

The work graph is generic. It is not rewrite-specific.

Work item kinds:

```text
research
spec
implementation
integration
conformance
review
scout
cleanup
```

Each work item stores:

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

Allowed statuses:

```text
pending
ready
claimed
planning
blocked_on_question
blocked_on_approval
implementing
verifying
needs_review
done
failed
abandoned
```

`workctl reconcile` computes derived readiness from dependencies, blockers, claims, questions, approvals, and impacted contracts.

## Contracts And Integration Safety

Contracts are first-class behavioral surfaces.

Examples:

```text
config.option-resolution
engine.download-lifecycle
rpc.add-uri-shape
session.file-format
```

Work items may publish and consume contracts. A contract records:

- id
- provider work or component
- consumers
- behavior summary
- invariants
- examples
- verification strategy
- open risks

If a work item changes a published contract, `workctl` computes impacted consumers and requires follow-up review, scout, or integration work.

Validation must fail when a contract has meaningful providers and consumers but no integration coverage.

This is the main safeguard against the failure mode observed in the aria2go rewrite: individually correct module work with weak boundary wiring.

## Questions, Decisions, And Approvals

These are separate concepts.

`question`

An agent needs human input to proceed. Workers, planners, reviewers, and scouts create structured questions. They do not ask the human directly.

`decision`

A recorded answer, policy, or constraint. Decisions are durable and included in relevant context packs.

`approval`

A state transition gate. Scope approval and plan approval are required. Risky action approvals are required when configured. Final project approval is optional.

The coordinator presents questions and approvals to the human and records the result through `workctl`.

## Context Packs

`workctl agent prompt --role <role> --work <work-id>` generates a role-specific prompt and context pack.

For a worker, the context pack includes:

- role instructions
- work item details
- required context files
- relevant contracts
- recent related events
- recorded decisions
- assumptions
- allowed write set
- gates
- expected evidence
- exact commands the agent must use

Context packs should be small enough for the target harness to pass into an agent without dumping unrelated repository history.

## Events And Evidence

`.workctl/events.jsonl` is append-only in normal operation.

Important event types:

```text
repo.initialized
intake.started
question.created
question.answered
decision.recorded
scope.drafted
scope.approved
plan.created
plan.approved
work.created
work.claimed
work.submitted
work.completed
contract.created
contract.changed
contract.impacted
assumption.recorded
risk.raised
gate.started
gate.passed
gate.failed
review.completed
scout.finding.created
```

Evidence attaches outputs to work items:

- gate output
- test logs
- diff summaries
- screenshots
- notes
- review findings
- conformance comparisons

Work cannot be completed without required evidence unless an approval explicitly waives it.

## Gate Execution

`workctl gate run <work-id>` runs configured gate commands and records the result.

Gate records include:

- command
- working directory
- start time
- end time
- exit code
- stdout/stderr capture or log path
- pass/fail status

Required gates must pass before `workctl work complete` succeeds. Failed gates move the work item back to a state where a worker or reviewer can act.

## Validation And Reconcile

`workctl validate` checks:

- state schema
- event schema
- work DAG cycles
- unknown dependencies
- invalid state transitions
- missing context files
- missing target parent directories
- allowed write set conflicts
- gate definitions
- contract provider/consumer references
- integration coverage
- stale or impossible blockers

`workctl reconcile` updates derived state:

- ready work queue
- stale claim detection
- impacted consumers after contract changes
- status summaries
- pending approval/question indexes

`reconcile` does not launch agents.

## Storage

State is repo-local and CLI-owned.

Canonical files:

```text
.workctl/config.yaml
.workctl/state.json
.workctl/events.jsonl
```

Artifacts live under:

```text
.workctl/artifacts/
.workctl/approvals/
.workctl/questions/
.workctl/context-packs/
.workctl/logs/
```

The first implementation may use JSON for state and JSONL for events. YAML is acceptable for user-editable config only.

## CLI And TUI

The first implementation is CLI only.

Commands should have clear human-readable output by default and stable JSON output for agent use.

The TUI is intentionally deferred. Later, `workctl ui` can provide a dashboard for intake, approvals, questions, work queues, contracts, gates, and events. The TUI must call the same internal command paths as the CLI.

## Out Of Scope

The first build does not include:

- model agent launching
- hosted service
- web dashboard
- TUI
- GitHub sync
- multi-machine coordination
- remote database
- hardcoded Codex, Claude Code, or DeepSeek integration

## Success Criteria

The first usable version succeeds when:

- `workctl init` prepares a repo and installs protocol/role instructions.
- A coordinator agent can start intake from a seed idea and record decisions.
- Scope and plan approvals are represented as structured approval objects.
- A planner can create contracts and work items.
- A worker can claim work, receive a context pack, record events, create questions, run gates, submit evidence, and complete work.
- A reviewer or scout can create follow-up work from contract or integration issues.
- `workctl validate` catches invalid state, missing artifacts, DAG errors, and missing integration coverage.
- The process works without agents directly editing `.workctl` state files.

## Self-Review

No placeholders are intentionally left in this spec. The design is scoped to a local CLI control plane and explicitly excludes model launching and TUI work. The architecture addresses the aria2go integration failure by making contracts, impact analysis, and integration coverage first-class instead of relying only on local ticket gates.
