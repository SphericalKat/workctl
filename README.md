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

Agents must use `workctl` commands to mutate state. They must not edit `.workctl/state.json` or `.workctl/events.jsonl` directly.

## Common Commands

```bash
workctl status
workctl status --json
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
workctl approval list --json
workctl approval answer approval-001 approved
workctl decision record --id decision-001 --summary "Use repo-local state only."
workctl decision list --json
```

Work, contracts, and gates:

```bash
workctl work create --id work-001 --kind implementation --role worker --title "Implement feature"
workctl work next --role worker --json
workctl work claim work-001 --agent agent-001
workctl gate run work-001 -- go test ./...
workctl work submit work-001 --evidence-type test --summary "go test ./... passed"
workctl work complete work-001
workctl contract list --json
workctl contract impact contract-001 --json
workctl contract changed contract-001 --summary "Provider behavior changed"
```

## Protocol

The human-readable protocol is in [docs/agent-protocol.md](docs/agent-protocol.md). `workctl init` also writes protocol and role files under `.workctl/protocol/` and `.workctl/skills/`.

## Development

Run the full verification suite:

```bash
go test ./...
go test -race ./...
go run ./cmd/workctl --help
```
