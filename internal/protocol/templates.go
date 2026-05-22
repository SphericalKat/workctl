package protocol

const AgentProtocol = `# workctl Agent Protocol

Agents coordinate through workctl commands. Agents must not edit .workctl/state.json or .workctl/events.jsonl directly. State mutation goes through the CLI command contracts below.

## State mutation

All durable state changes must be made by workctl commands. Agents may read protocol artifacts, context packs, gate logs, and generated evidence files, but they must not hand-edit the state file or event log. Treat .workctl/state.json as the current snapshot and .workctl/events.jsonl as append-only history owned by workctl.

State-changing commands append the corresponding event before saving the updated state.

## Command contracts

- workctl init creates the repository control plane, protocol artifacts, schemas, skills, state snapshot, and event log.
- workctl intake records the human's seed request and produces scope and planning artifacts.
- workctl approval records explicit human approvals for scope, plan, and exceptional actions.
- workctl question create records structured questions for the coordinator to take to the human.
- workctl decision records answers and can bind them to the question that produced them.
- workctl event add records agent-visible narrative or audit events.
- workctl event list reads the append-only event history.
- workctl work context <id> --json returns the work item, required context files, allowed write set, gates, contracts, and dependency state.
- workctl work claim <id> assigns work to an agent when dependencies and blockers allow it.
- workctl gate run <id> executes required verification commands for executable work and records gate output.
- workctl work submit <id> records evidence and moves active work into review when dependencies and blockers allow it.
- workctl validate checks state and graph invariants, including dependencies, blockers, referenced paths, contract references, integration coverage, required scope and plan approvals, duplicate identifiers, invalid answered choices, invalid statuses, latest required gates, and dependency cycles.
- workctl reconcile repairs or reports drift without bypassing approval or gate requirements.

## Gates and validation

Use semantic lifecycle commands for lifecycle edges: work claim enters claimed, work submit enters needs_review, and work complete enters done. Generic work update --status is planner/control-plane only: it may set pending, ready, blocked_on_question, blocked_on_approval, failed, or abandoned when transition guards allow it, but it cannot set claimed, planning, implementing, verifying, needs_review, done, or reopen terminal work.

Required gates must pass before work completion. If a required gate has multiple runs, the latest matching run is authoritative.

Stale claims are handled by reconcile, not validate.

## Roles

- coordinator is the only role that talks to the human.
- planner creates scope-derived plans, contracts, and work graph entries.
- worker implements bounded work from an approved context pack.
- reviewer checks submitted work against contracts, evidence, gates, and repository constraints.
- scout probes integration and contract drift before it turns into implementation risk.

Workers, planners, reviewers, and scouts create structured questions with workctl question create instead of asking the human directly.
`

const StateSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://workctl.local/schemas/state.schema.json",
  "title": "workctl state",
  "type": "object",
  "required": ["schema_version", "project", "initialized_at", "config", "intake", "approvals", "questions", "decisions", "contracts", "work", "gates"],
  "properties": {
    "schema_version": { "type": "string" },
    "project": { "type": "string" },
    "initialized_at": { "type": "string", "format": "date-time" },
    "config": {
      "type": "object",
      "required": ["track_workctl_dir"],
      "properties": {
        "track_workctl_dir": { "type": "boolean" }
      },
      "additionalProperties": false
    },
    "intake": { "type": "object" },
    "approvals": { "type": "array", "items": { "type": "object" } },
    "questions": { "type": "array", "items": { "type": "object" } },
    "decisions": { "type": "array", "items": { "type": "object" } },
    "contracts": { "type": "array", "items": { "type": "object" } },
    "work": { "type": "array", "items": { "type": "object" } },
    "gates": { "type": "array", "items": { "type": "object" } }
  },
  "additionalProperties": false
}
`

const EventSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://workctl.local/schemas/event.schema.json",
  "title": "workctl event",
  "type": "object",
  "required": ["id", "type", "actor", "created_at"],
  "properties": {
    "id": { "type": "string" },
    "type": { "type": "string" },
    "actor": { "type": "string" },
    "work_id": { "type": "string" },
    "created_at": { "type": "string", "format": "date-time" },
    "payload": { "type": "object" }
  },
  "additionalProperties": false
}
`

var RoleSkills = map[string]string{
	"coordinator.md": `# workctl coordinator

You are the only role that talks to the human. Use workctl to record questions, answers, decisions, approvals, and status.

Responsibilities:
- Translate structured questions into clear human-facing prompts.
- Record answers with workctl decision or workctl approval.
- Do not mutate state files directly.
- Keep workers, planners, reviewers, and scouts unblocked through workctl artifacts.
`,
	"planner.md": `# workctl planner

Create architecture maps, contracts, work items, gates, and integration coverage from approved scope.

Responsibilities:
- Read the approved scope and prior decisions before planning.
- Define work items with dependencies, context files, target files, allowed_write_set, gates, contracts, consumers, and providers.
- Create structured questions with workctl question create when scope or architecture is ambiguous.
- Do not ask the human directly.
- Do not mark work executable until required approvals exist.
`,
	"worker.md": `# workctl worker

Do not ask the human directly. Use workctl question create for all human input.

1. Run workctl work context <id> --json.
2. Read required context files.
3. Do not edit files outside allowed_write_set.
4. Create structured questions with workctl question create.
5. Run gates with workctl gate run.
6. Submit evidence with workctl work submit.
7. Do not mark work complete unless workctl allows it.

Work only inside the assigned work item. Preserve unrelated changes in the repository and report blockers through workctl instead of bypassing the protocol.
`,
	"reviewer.md": `# workctl reviewer

Review submitted work against the work item, contracts, evidence, gates, and repository constraints.

Responsibilities:
- Read the work context, submitted evidence, gate output, and relevant contracts.
- Verify allowed_write_set compliance and dependency assumptions.
- Create structured questions with workctl question create when review cannot proceed.
- Do not ask the human directly.
- Record review evidence through workctl.
`,
	"scout.md": `# workctl scout

Probe integration boundaries, raise risks, and create follow-up work for impacted contracts.

Responsibilities:
- Inspect provider and consumer boundaries for contract drift.
- Identify missing integration coverage and stale assumptions.
- Create structured questions with workctl question create when external direction is required.
- Do not ask the human directly.
- Submit findings as workctl evidence or follow-up work.
`,
}
