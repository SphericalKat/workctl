package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sphericalkat/workctl/internal/approval"
	"github.com/sphericalkat/workctl/internal/contextpack"
	"github.com/sphericalkat/workctl/internal/contract"
	"github.com/sphericalkat/workctl/internal/decision"
	"github.com/sphericalkat/workctl/internal/gate"
	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/intake"
	"github.com/sphericalkat/workctl/internal/question"
	"github.com/sphericalkat/workctl/internal/reconcile"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
	"github.com/sphericalkat/workctl/internal/validate"
	"github.com/sphericalkat/workctl/internal/work"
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
	case "init":
		root := cfg.Cwd
		if root == "" {
			root = "."
		}
		fs := flag.NewFlagSet("init", flag.ContinueOnError)
		fs.SetOutput(cfg.Stderr)
		track := fs.Bool("track", false, "")
		ignore := fs.Bool("ignore", false, "")
		if err := fs.Parse(cfg.Args[1:]); err != nil {
			return 2
		}
		if rejectUnexpectedArgs(cfg, "workctl init", fs.Args()) {
			return 2
		}
		if *track && *ignore {
			_, _ = fmt.Fprintln(cfg.Stderr, "workctl init: --track and --ignore are mutually exclusive")
			return 2
		}
		trackWorkctlDir := true
		if *ignore {
			trackWorkctlDir = false
		}
		if err := initx.Run(root, initx.Options{TrackWorkctlDir: trackWorkctlDir}); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl init: %v\n", err)
			return 1
		}
		writeLine(cfg.Stdout, "Initialized workctl in %s", root)
		return 0
	case "status":
		return runStatus(cfg, cfg.Args[1:])
	case "event":
		return runEvent(cfg, cfg.Args[1:])
	case "intake":
		return runIntake(cfg, cfg.Args[1:])
	case "agent":
		return runAgent(cfg, cfg.Args[1:])
	case "question":
		return runQuestion(cfg, cfg.Args[1:])
	case "approval":
		return runApproval(cfg, cfg.Args[1:])
	case "decision":
		return runDecision(cfg, cfg.Args[1:])
	case "work":
		return runWork(cfg, cfg.Args[1:])
	case "contract":
		return runContract(cfg, cfg.Args[1:])
	case "gate":
		return runGate(cfg, cfg.Args[1:])
	case "validate":
		return runValidate(cfg, cfg.Args[1:])
	case "reconcile":
		return runReconcile(cfg, cfg.Args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl: unknown command %q\n", cfg.Args[0])
		return 2
	}
}

func runReconcile(cfg Config, args []string) int {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl reconcile", fs.Args()) {
		return 2
	}

	summary, err := reconcile.Run(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl reconcile: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, summary); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl reconcile: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "Ready: %d", summary.Ready)
	writeLine(cfg.Stdout, "Swept claims: %d", len(summary.SweptClaims))
	writeLine(cfg.Stdout, "Impacted: %d", len(summary.Impacted))
	return 0
}

func runValidate(cfg Config, args []string) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl validate", fs.Args()) {
		return 2
	}

	result, err := validate.Run(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl validate: %v\n", err)
		return 2
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, result); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl validate: %v\n", err)
			return 2
		}
		if result.OK {
			return 0
		}
		return 1
	}

	if result.OK {
		writeLine(cfg.Stdout, "Validation OK")
		return 0
	}
	for _, finding := range result.Findings {
		target := finding.Target
		if target == "" {
			target = finding.WorkID
		}
		if target == "" {
			writeLine(cfg.Stdout, "%s\t%s\t%s", finding.Severity, finding.Code, finding.Message)
			continue
		}
		writeLine(cfg.Stdout, "%s\t%s\t%s\t%s", finding.Severity, finding.Code, target, finding.Message)
	}
	return 1
}

func runGate(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl gate: expected subcommand run")
		return 2
	}
	switch args[0] {
	case "run":
		return runGateRun(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl gate: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runGateRun(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl gate run: work id is required")
		return 2
	}
	if len(args) == 1 || args[1] != "--" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl gate run: -- separator is required")
		return 2
	}
	if len(args) == 2 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl gate run: command is required")
		return 2
	}

	run, err := gate.Run(rootFromConfig(cfg), args[0], gate.Command{
		Name: args[2],
		Args: args[3:],
	})
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl gate run: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Gate %s %s", run.ID, run.Status)
	if run.ExitCode != 0 {
		return run.ExitCode
	}
	return 0
}

func runAgent(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl agent: expected subcommand prompt")
		return 2
	}
	switch args[0] {
	case "prompt":
		return runAgentPrompt(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl agent: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runAgentPrompt(cfg Config, args []string) int {
	fs := flag.NewFlagSet("agent prompt", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	role := fs.String("role", "", "")
	workID := fs.String("work", "", "")
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl agent prompt", fs.Args()) {
		return 2
	}
	if *role == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl agent prompt: --role is required")
		return 2
	}

	pack, err := contextpack.Build(rootFromConfig(cfg), state.Role(*role), *workID)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl agent prompt: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, pack); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl agent prompt: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "%s", pack.Prompt)
	return 0
}

func runContract(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract: expected subcommand create, list, impact, or changed")
		return 2
	}
	switch args[0] {
	case "create":
		return runContractCreate(cfg, args[1:])
	case "list":
		return runContractList(cfg, args[1:])
	case "impact":
		return runContractImpact(cfg, args[1:])
	case "changed":
		return runContractChanged(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runContractCreate(cfg Config, args []string) int {
	fs := flag.NewFlagSet("contract create", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	id := fs.String("id", "", "")
	provider := fs.String("provider", "", "")
	summary := fs.String("summary", "", "")
	verification := fs.String("verification", "", "")
	var consumers, invariants, examples, openRisks listFlag
	fs.Var(&consumers, "consumer", "")
	fs.Var(&consumers, "consumers", "")
	fs.Var(&invariants, "invariant", "")
	fs.Var(&invariants, "invariants", "")
	fs.Var(&examples, "example", "")
	fs.Var(&examples, "examples", "")
	fs.Var(&openRisks, "open-risk", "")
	fs.Var(&openRisks, "open-risks", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl contract create", fs.Args()) {
		return 2
	}
	if *id == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract create: --id is required")
		return 2
	}
	if *provider == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract create: --provider is required")
		return 2
	}
	if *summary == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract create: --summary is required")
		return 2
	}

	if err := contract.Create(rootFromConfig(cfg), state.Contract{
		ID:           *id,
		Provider:     *provider,
		Consumers:    consumers.Values(),
		Summary:      *summary,
		Invariants:   invariants.Values(),
		Examples:     examples.Values(),
		Verification: *verification,
		OpenRisks:    openRisks.Values(),
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract create: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Created contract %s", *id)
	return 0
}

func runContractList(cfg Config, args []string) int {
	fs := flag.NewFlagSet("contract list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl contract list", fs.Args()) {
		return 2
	}

	contracts, err := contract.List(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract list: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, contracts); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract list: %v\n", err)
			return 1
		}
		return 0
	}
	for _, c := range contracts {
		writeLine(cfg.Stdout, "%s\t%s\t%s", c.ID, c.Provider, c.Summary)
	}
	return 0
}

func runContractImpact(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract impact: contract id is required")
		return 2
	}
	contractID := args[0]
	fs := flag.NewFlagSet("contract impact", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl contract impact", fs.Args()) {
		return 2
	}

	items, err := contract.Impact(rootFromConfig(cfg), contractID)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract impact: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, items); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract impact: %v\n", err)
			return 1
		}
		return 0
	}
	for _, item := range items {
		writeLine(cfg.Stdout, "%s\t%s\t%s", item.ID, item.Status, item.Title)
	}
	return 0
}

func runContractChanged(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract changed: contract id is required")
		return 2
	}
	contractID := args[0]
	fs := flag.NewFlagSet("contract changed", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	summary := fs.String("summary", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl contract changed", fs.Args()) {
		return 2
	}
	if *summary == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl contract changed: --summary is required")
		return 2
	}

	if err := contract.MarkChanged(rootFromConfig(cfg), contractID, *summary); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl contract changed: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Marked contract %s changed", contractID)
	return 0
}

func runWork(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work: expected subcommand create, update, next, claim, context, submit, or complete")
		return 2
	}
	switch args[0] {
	case "create":
		return runWorkCreate(cfg, args[1:])
	case "update":
		return runWorkUpdate(cfg, args[1:])
	case "next":
		return runWorkNext(cfg, args[1:])
	case "claim":
		return runWorkClaim(cfg, args[1:])
	case "context":
		return runWorkContext(cfg, args[1:])
	case "submit":
		return runWorkSubmit(cfg, args[1:])
	case "complete":
		return runWorkComplete(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runWorkCreate(cfg Config, args []string) int {
	fs := flag.NewFlagSet("work create", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	id := fs.String("id", "", "")
	kind := fs.String("kind", "", "")
	role := fs.String("role", "", "")
	title := fs.String("title", "", "")
	status := fs.String("status", string(state.WorkPending), "")
	claimTTL := fs.Int("claim-ttl", 0, "")
	var dependsOn, blockedBy, contextFiles, targetFiles, testFiles, allowedWrite, gates, consumes, publishes listFlag
	fs.Var(&dependsOn, "depends-on", "")
	fs.Var(&blockedBy, "blocked-by", "")
	fs.Var(&contextFiles, "context-file", "")
	fs.Var(&targetFiles, "target-file", "")
	fs.Var(&testFiles, "test-file", "")
	fs.Var(&allowedWrite, "allowed-write", "")
	fs.Var(&gates, "gate", "")
	fs.Var(&consumes, "consumes", "")
	fs.Var(&publishes, "publishes", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work create", fs.Args()) {
		return 2
	}
	if *id == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work create: --id is required")
		return 2
	}
	if *kind == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work create: --kind is required")
		return 2
	}
	if *role == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work create: --role is required")
		return 2
	}
	if *title == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work create: --title is required")
		return 2
	}
	if err := work.Create(rootFromConfig(cfg), state.WorkItem{
		ID:              *id,
		Kind:            state.WorkKind(*kind),
		Role:            state.Role(*role),
		Status:          state.WorkStatus(*status),
		Title:           *title,
		DependsOn:       dependsOn.Values(),
		BlockedBy:       blockedBy.Values(),
		ContextFiles:    contextFiles.Values(),
		TargetFiles:     targetFiles.Values(),
		TestFiles:       testFiles.Values(),
		AllowedWriteSet: allowedWrite.Values(),
		Gates:           gates.Values(),
		Consumes:        consumes.Values(),
		Publishes:       publishes.Values(),
		ClaimTTLSeconds: *claimTTL,
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work create: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Created work %s", *id)
	return 0
}

func runWorkUpdate(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work update: id is required")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("work update", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	status := optionalStringFlag(fs, "status")
	title := optionalStringFlag(fs, "title")
	kind := optionalStringFlag(fs, "kind")
	role := optionalStringFlag(fs, "role")
	claimTTL := optionalIntFlag(fs, "claim-ttl")
	var dependsOn, blockedBy, contextFiles, targetFiles, testFiles, allowedWrite, gates, consumes, publishes listFlag
	fs.Var(&dependsOn, "depends-on", "")
	fs.Var(&blockedBy, "blocked-by", "")
	fs.Var(&contextFiles, "context-file", "")
	fs.Var(&targetFiles, "target-file", "")
	fs.Var(&testFiles, "test-file", "")
	fs.Var(&allowedWrite, "allowed-write", "")
	fs.Var(&gates, "gate", "")
	fs.Var(&consumes, "consumes", "")
	fs.Var(&publishes, "publishes", "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work update", fs.Args()) {
		return 2
	}

	input := work.UpdateInput{
		Status:          status.Value(),
		Title:           title.Value(),
		Kind:            kind.Value(),
		Role:            role.Value(),
		DependsOn:       dependsOn.ValuePtr(),
		BlockedBy:       blockedBy.ValuePtr(),
		ContextFiles:    contextFiles.ValuePtr(),
		TargetFiles:     targetFiles.ValuePtr(),
		TestFiles:       testFiles.ValuePtr(),
		AllowedWriteSet: allowedWrite.ValuePtr(),
		Gates:           gates.ValuePtr(),
		Consumes:        consumes.ValuePtr(),
		Publishes:       publishes.ValuePtr(),
		ClaimTTLSeconds: claimTTL.Value(),
	}
	if err := work.Update(rootFromConfig(cfg), id, input); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work update: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Updated work %s", id)
	return 0
}

func runWorkNext(cfg Config, args []string) int {
	fs := flag.NewFlagSet("work next", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	role := fs.String("role", "", "")
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work next", fs.Args()) {
		return 2
	}
	if *role == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work next: --role is required")
		return 2
	}
	items, err := work.Next(rootFromConfig(cfg), state.Role(*role))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work next: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, items); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl work next: %v\n", err)
			return 1
		}
		return 0
	}
	for _, item := range items {
		writeLine(cfg.Stdout, "%s\t%s\t%s", item.ID, item.Status, item.Title)
	}
	return 0
}

func runWorkClaim(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work claim: id is required")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("work claim", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	agent := fs.String("agent", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work claim", fs.Args()) {
		return 2
	}
	if *agent == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work claim: --agent is required")
		return 2
	}
	if err := work.Claim(rootFromConfig(cfg), id, *agent); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work claim: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Claimed work %s", id)
	return 0
}

func runWorkContext(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work context: id is required")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("work context", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work context", fs.Args()) {
		return 2
	}
	item, err := work.Context(rootFromConfig(cfg), id)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work context: %v\n", err)
		return 1
	}
	if *jsonOut {
		pack, err := contextpack.Build(rootFromConfig(cfg), item.Role, id)
		if err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl work context: %v\n", err)
			return 1
		}
		if err := writeJSON(cfg.Stdout, pack); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl work context: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "%s\t%s\t%s", item.ID, item.Status, item.Title)
	return 0
}

func runWorkSubmit(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work submit: id is required")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("work submit", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	evidenceType := fs.String("evidence-type", "", "")
	summary := fs.String("summary", "", "")
	path := fs.String("path", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl work submit", fs.Args()) {
		return 2
	}
	if *evidenceType == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work submit: --evidence-type is required")
		return 2
	}
	if *summary == "" && *path == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl work submit: --summary or --path is required")
		return 2
	}
	if err := work.Submit(rootFromConfig(cfg), id, state.Evidence{
		Type:    *evidenceType,
		Summary: *summary,
		Path:    *path,
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work submit: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Submitted work %s", id)
	return 0
}

func runWorkComplete(cfg Config, args []string) int {
	if len(args) != 1 {
		if len(args) > 1 {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl work complete: unexpected argument %q\n", args[1])
		} else {
			_, _ = fmt.Fprintln(cfg.Stderr, "workctl work complete: id is required")
		}
		return 2
	}
	if err := work.Complete(rootFromConfig(cfg), args[0]); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl work complete: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Completed work %s", args[0])
	return 0
}

func runIntake(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl intake: expected subcommand start, status, draft-scope, approve-scope, draft-plan, or approve-plan")
		return 2
	}
	switch args[0] {
	case "start":
		return runIntakeStart(cfg, args[1:])
	case "status":
		return runIntakeStatus(cfg, args[1:])
	case "draft-scope":
		return runIntakeDraftScope(cfg, args[1:])
	case "approve-scope":
		return runIntakeApproveScope(cfg, args[1:])
	case "draft-plan":
		return runIntakeDraftPlan(cfg, args[1:])
	case "approve-plan":
		return runIntakeApprovePlan(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runIntakeStart(cfg Config, args []string) int {
	if len(args) != 1 {
		if len(args) > 1 {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake start: unexpected argument %q\n", args[1])
		} else {
			_, _ = fmt.Fprintln(cfg.Stderr, "workctl intake start: seed is required")
		}
		return 2
	}
	if err := intake.Start(rootFromConfig(cfg), args[0]); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake start: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Started intake")
	return 0
}

func runIntakeStatus(cfg Config, args []string) int {
	fs := flag.NewFlagSet("intake status", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl intake status", fs.Args()) {
		return 2
	}

	current, err := intake.Status(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake status: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, current); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake status: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "%s", current.Status)
	return 0
}

func runIntakeDraftScope(cfg Config, args []string) int {
	fs := flag.NewFlagSet("intake draft-scope", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	bodyFile := fs.String("body-file", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl intake draft-scope", fs.Args()) {
		return 2
	}
	if *bodyFile == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl intake draft-scope: --body-file is required")
		return 2
	}
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake draft-scope: %v\n", err)
		return 1
	}
	path, err := intake.DraftScope(rootFromConfig(cfg), string(body))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake draft-scope: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Drafted scope %s", path)
	return 0
}

func runIntakeApproveScope(cfg Config, args []string) int {
	if rejectUnexpectedArgs(cfg, "workctl intake approve-scope", args) {
		return 2
	}
	if err := intake.ApproveScope(rootFromConfig(cfg)); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake approve-scope: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Approved scope")
	return 0
}

func runIntakeDraftPlan(cfg Config, args []string) int {
	fs := flag.NewFlagSet("intake draft-plan", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	bodyFile := fs.String("body-file", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl intake draft-plan", fs.Args()) {
		return 2
	}
	if *bodyFile == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl intake draft-plan: --body-file is required")
		return 2
	}
	body, err := os.ReadFile(*bodyFile)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake draft-plan: %v\n", err)
		return 1
	}
	path, err := intake.DraftPlan(rootFromConfig(cfg), string(body))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake draft-plan: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Drafted plan %s", path)
	return 0
}

func runIntakeApprovePlan(cfg Config, args []string) int {
	if rejectUnexpectedArgs(cfg, "workctl intake approve-plan", args) {
		return 2
	}
	if err := intake.ApprovePlan(rootFromConfig(cfg)); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl intake approve-plan: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Approved plan")
	return 0
}

func runQuestion(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl question: expected subcommand list, create, or answer")
		return 2
	}
	switch args[0] {
	case "list":
		return runQuestionList(cfg, args[1:])
	case "create":
		return runQuestionCreate(cfg, args[1:])
	case "answer":
		return runQuestionAnswer(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runQuestionList(cfg Config, args []string) int {
	fs := flag.NewFlagSet("question list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl question list", fs.Args()) {
		return 2
	}

	questions, err := question.List(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question list: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, questions); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl question list: %v\n", err)
			return 1
		}
		return 0
	}
	for _, q := range questions {
		writeLine(cfg.Stdout, "%s\t%s\t%s", q.ID, q.Status, q.Prompt)
	}
	return 0
}

func runQuestionCreate(cfg Config, args []string) int {
	fs := flag.NewFlagSet("question create", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	workID := fs.String("work", "", "")
	prompt := fs.String("prompt", "", "")
	kind := fs.String("kind", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl question create", fs.Args()) {
		return 2
	}
	if *prompt == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl question create: --prompt is required")
		return 2
	}
	if *kind == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl question create: --kind is required")
		return 2
	}
	if *workID != "" {
		if _, err := work.Context(rootFromConfig(cfg), *workID); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl question create: %v\n", err)
			return 1
		}
	}
	if err := question.Create(rootFromConfig(cfg), state.Question{
		WorkID: *workID,
		Kind:   *kind,
		Prompt: *prompt,
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question create: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Created question")
	return 0
}

func runQuestionAnswer(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl question answer: id is required")
		return 2
	}
	id := args[0]
	fs := flag.NewFlagSet("question answer", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	answer := fs.String("answer", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl question answer", fs.Args()) {
		return 2
	}
	if *answer == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl question answer: --answer is required")
		return 2
	}
	if err := question.Answer(rootFromConfig(cfg), id, *answer); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question answer: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Answered question %s", id)
	return 0
}

func runApproval(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl approval: expected subcommand create, list, or answer")
		return 2
	}
	switch args[0] {
	case "create":
		return runApprovalCreate(cfg, args[1:])
	case "list":
		return runApprovalList(cfg, args[1:])
	case "answer":
		return runApprovalAnswer(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runApprovalCreate(cfg Config, args []string) int {
	fs := flag.NewFlagSet("approval create", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	id := fs.String("id", "", "")
	typ := fs.String("type", "", "")
	title := fs.String("title", "", "")
	summary := fs.String("summary", "", "")
	artifact := fs.String("artifact", "", "")
	jsonOut := fs.Bool("json", false, "")
	var options listFlag
	fs.Var(&options, "option", "")
	fs.Var(&options, "options", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl approval create", fs.Args()) {
		return 2
	}
	if *typ == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl approval create: --type is required")
		return 2
	}
	if *title == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl approval create: --title is required")
		return 2
	}
	created, err := approval.Create(rootFromConfig(cfg), state.Approval{
		ID:       *id,
		Type:     *typ,
		Title:    *title,
		Summary:  *summary,
		Artifact: *artifact,
		Options:  options.Values(),
	})
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval create: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, created); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval create: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "Created approval %s", created.ID)
	return 0
}

func runApprovalList(cfg Config, args []string) int {
	fs := flag.NewFlagSet("approval list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl approval list", fs.Args()) {
		return 2
	}

	approvals, err := approval.List(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval list: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, approvals); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval list: %v\n", err)
			return 1
		}
		return 0
	}
	for _, approval := range approvals {
		writeLine(cfg.Stdout, "%s\t%s\t%s", approval.ID, approval.Status, approval.Type)
	}
	return 0
}

func runApprovalAnswer(cfg Config, args []string) int {
	if len(args) != 2 {
		if len(args) > 2 {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval answer: unexpected argument %q\n", args[2])
		} else {
			_, _ = fmt.Fprintln(cfg.Stderr, "workctl approval answer: id and choice are required")
		}
		return 2
	}
	if err := approval.Answer(rootFromConfig(cfg), args[0], args[1]); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval answer: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Answered approval %s", args[0])
	return 0
}

func runStatus(cfg Config, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl status", fs.Args()) {
		return 2
	}

	st, err := store.New(rootFromConfig(cfg)).LoadState()
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl status: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, st); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl status: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "Project: %s", st.Project)
	writeLine(cfg.Stdout, "Work items: %d", len(st.Work))
	writeLine(cfg.Stdout, "Questions: %d", len(st.Questions))
	writeLine(cfg.Stdout, "Approvals: %d", len(st.Approvals))
	return 0
}

func runEvent(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl event: expected subcommand add or list")
		return 2
	}
	switch args[0] {
	case "add":
		return runEventAdd(cfg, args[1:])
	case "list":
		return runEventList(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl event: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runEventList(cfg Config, args []string) int {
	fs := flag.NewFlagSet("event list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl event list", fs.Args()) {
		return 2
	}

	events, err := store.New(rootFromConfig(cfg)).LoadEvents()
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl event list: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, events); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl event list: %v\n", err)
			return 1
		}
		return 0
	}
	for _, evt := range events {
		writeLine(cfg.Stdout, "%s\t%s\t%s", evt.CreatedAt, evt.Type, evt.ID)
	}
	return 0
}

func runEventAdd(cfg Config, args []string) int {
	fs := flag.NewFlagSet("event add", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	eventType := fs.String("type", "", "")
	summary := fs.String("summary", "", "")
	workID := fs.String("work", "", "")
	jsonOut := fs.Bool("json", false, "")
	payloadFlags := stringList{}
	fs.Var(&payloadFlags, "payload", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl event add", fs.Args()) {
		return 2
	}
	if *eventType == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl event add: --type is required")
		return 2
	}
	if *summary == "" && len(payloadFlags) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl event add: --summary or --payload is required")
		return 2
	}

	payload, err := parsePayload(payloadFlags)
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl event add: %v\n", err)
		return 2
	}
	if *summary != "" {
		payload["summary"] = *summary
	}

	now := time.Now().UTC()
	evt := state.Event{
		ID:        fmt.Sprintf("evt-%d", now.UnixNano()),
		Type:      *eventType,
		Actor:     "workctl",
		WorkID:    *workID,
		CreatedAt: now.Format(time.RFC3339),
		Payload:   payload,
	}
	if err := store.New(rootFromConfig(cfg)).AppendEvent(evt); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl event add: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, evt); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl event add: %v\n", err)
			return 1
		}
		return 0
	}
	writeLine(cfg.Stdout, "Added event %s", evt.ID)
	return 0
}

type stringList []string

func (l *stringList) String() string {
	return strings.Join(*l, ",")
}

func (l *stringList) Set(value string) error {
	*l = append(*l, value)
	return nil
}

func parsePayload(values []string) (map[string]any, error) {
	payload := make(map[string]any, len(values)+1)
	for _, value := range values {
		key, val, ok := strings.Cut(value, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("--payload must be key=value")
		}
		payload[key] = val
	}
	return payload, nil
}

func runDecision(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl decision: expected subcommand record or list")
		return 2
	}
	switch args[0] {
	case "record":
		return runDecisionRecord(cfg, args[1:])
	case "list":
		return runDecisionList(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl decision: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runDecisionRecord(cfg Config, args []string) int {
	fs := flag.NewFlagSet("decision record", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	id := fs.String("id", "", "")
	summary := fs.String("summary", "", "")
	questionID := fs.String("question-id", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl decision record", fs.Args()) {
		return 2
	}
	if *id == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl decision record: --id is required")
		return 2
	}
	if *summary == "" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl decision record: --summary is required")
		return 2
	}
	if err := decision.Record(rootFromConfig(cfg), decision.Input{
		ID:         *id,
		QuestionID: *questionID,
		Summary:    *summary,
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl decision record: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Recorded decision %s", *id)
	return 0
}

func runDecisionList(cfg Config, args []string) int {
	fs := flag.NewFlagSet("decision list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if rejectUnexpectedArgs(cfg, "workctl decision list", fs.Args()) {
		return 2
	}

	st, err := store.New(rootFromConfig(cfg)).LoadState()
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl decision list: %v\n", err)
		return 1
	}
	if *jsonOut {
		if err := writeJSON(cfg.Stdout, st.Decisions); err != nil {
			_, _ = fmt.Fprintf(cfg.Stderr, "workctl decision list: %v\n", err)
			return 1
		}
		return 0
	}
	for _, d := range st.Decisions {
		writeLine(cfg.Stdout, "%s\t%s", d.ID, d.Summary)
	}
	return 0
}

func rootFromConfig(cfg Config) string {
	if cfg.Cwd != "" {
		return cfg.Cwd
	}
	return "."
}

func rejectUnexpectedArgs(cfg Config, command string, args []string) bool {
	if len(args) == 0 {
		return false
	}
	_, _ = fmt.Fprintf(cfg.Stderr, "%s: unexpected argument %q\n", command, args[0])
	return true
}

type listFlag struct {
	values []string
	set    bool
}

func (f *listFlag) Set(value string) error {
	f.set = true
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			f.values = append(f.values, part)
		}
	}
	return nil
}

func (f *listFlag) String() string {
	return strings.Join(f.values, ",")
}

func (f *listFlag) Values() []string {
	if len(f.values) == 0 {
		return nil
	}
	return append([]string(nil), f.values...)
}

func (f *listFlag) ValuePtr() *[]string {
	if !f.set {
		return nil
	}
	values := f.Values()
	if values == nil {
		values = []string{}
	}
	return &values
}

type optionalString struct {
	value string
	set   bool
}

func optionalStringFlag(fs *flag.FlagSet, name string) *optionalString {
	value := &optionalString{}
	fs.Var(value, name, "")
	return value
}

func (v *optionalString) Set(value string) error {
	v.value = value
	v.set = true
	return nil
}

func (v *optionalString) String() string {
	return v.value
}

func (v *optionalString) Value() *string {
	if !v.set {
		return nil
	}
	value := v.value
	return &value
}

type optionalInt struct {
	value int
	set   bool
}

func optionalIntFlag(fs *flag.FlagSet, name string) *optionalInt {
	value := &optionalInt{}
	fs.Var(value, name, "")
	return value
}

func (v *optionalInt) Set(value string) error {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return err
	}
	v.value = parsed
	v.set = true
	return nil
}

func (v *optionalInt) String() string {
	return strconv.Itoa(v.value)
}

func (v *optionalInt) Value() *int {
	if !v.set {
		return nil
	}
	value := v.value
	return &value
}

func printHelp(w io.Writer) {
	writeLine(w, "workctl coordinates harness-managed agents with repo-local state.")
	writeLine(w, "")
	writeLine(w, "Commands:")
	writeLine(w, "  init")
	writeLine(w, "  status")
	writeLine(w, "  intake")
	writeLine(w, "    start, status, draft-scope, approve-scope, draft-plan, approve-plan")
	writeLine(w, "  agent")
	writeLine(w, "  approval")
	writeLine(w, "    create, list, answer")
	writeLine(w, "  question")
	writeLine(w, "  decision")
	writeLine(w, "  work")
	writeLine(w, "    create, update, next, claim, context, submit, complete")
	writeLine(w, "  contract")
	writeLine(w, "    create, list, impact, changed")
	writeLine(w, "  event add")
	writeLine(w, "  event list")
	writeLine(w, "  gate")
	writeLine(w, "  validate")
	writeLine(w, "  reconcile")
}
