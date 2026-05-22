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

State-changing commands append events and then save the updated state. Agent-facing commands that need machine parsing should use `--json` when available.

Core commands:

```text
workctl init
workctl status [--json]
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
workctl approval list [--json]
workctl approval answer <approval-id> <choice>
workctl decision record --id <id> --summary <summary> [--question-id <question-id>]
workctl decision list [--json]
```

Work commands:

```text
workctl work create --id <id> --kind <kind> --role <role> --title <title>
workctl work next --role <role> [--json]
workctl work claim <work-id> --agent <agent-id>
workctl work submit <work-id> --evidence-type <type> [--summary <summary>] [--path <path>]
workctl work complete <work-id>
```

Contract and gate commands:

```text
workctl contract list [--json]
workctl contract impact <contract-id> [--json]
workctl contract changed <contract-id> --summary <summary>
workctl gate run <work-id> -- <command> [args...]
```

## State Mutation Rules

All durable state changes must go through `workctl` commands. Agents may read protocol artifacts, context packs, gate logs, and generated evidence files, but they must not hand-edit `.workctl/state.json` or `.workctl/events.jsonl`.

`.workctl/state.json` is the current snapshot. `.workctl/events.jsonl` is append-only history owned by `workctl`.

The normal mutation sequence is:

1. Load current state.
2. Validate the requested transition.
3. Append an event.
4. Save the new state.

If a command fails, agents should report the failure or create a structured question instead of bypassing the protocol.

## Questions And Approvals

A question asks for human input needed to proceed. Non-coordinator roles create questions with `workctl question create`; the coordinator presents them to the human and records answers with `workctl question answer` or `workctl decision record`.

An approval gates a transition or exceptional action. Scope approval and plan approval are explicit approval objects in the protocol. Gate waivers and other risky actions should also be represented as approvals.

A decision records a durable answer, policy, or constraint. Decisions should be included in relevant context packs so later agents do not need to ask the same question again.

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

## Contracts

Contracts describe important provider and consumer boundaries. A contract records the behavior summary, invariants, examples, verification strategy, consumers, providers, and open risks.

When a provider changes a contract, `workctl contract changed` records the change. `workctl contract impact` identifies work items or consumers that may need review, scout, or integration work.

Validation should fail when meaningful provider and consumer relationships lack integration coverage.

## Gates

Gates are verification commands attached to work. `workctl gate run <work-id> -- <command> [args...]` executes a command and records the result.

A gate record includes the command, exit code, status, and captured output or log reference. Required gates must pass before work completion unless an explicit approval waives the requirement.

## Validation

`workctl validate` checks state and graph invariants, including dependencies, blockers, context files, allowed write sets, gate definitions, contract references, integration coverage, and stale or impossible states.

Agents should run validation before submitting or completing meaningful work. If validation fails, fix the issue through normal commands or create a structured question when human direction is required.

## Reconcile

`workctl reconcile` updates derived state and reports drift. It can compute ready work, sweep stale claims, and identify impacted consumers after contract changes.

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
