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
