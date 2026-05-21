package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sphericalkat/workctl/internal/approval"
	"github.com/sphericalkat/workctl/internal/decision"
	"github.com/sphericalkat/workctl/internal/initx"
	"github.com/sphericalkat/workctl/internal/intake"
	"github.com/sphericalkat/workctl/internal/question"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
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
		if err := initx.Run(root, initx.Options{TrackWorkctlDir: true}); err != nil {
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
	case "question":
		return runQuestion(cfg, cfg.Args[1:])
	case "approval":
		return runApproval(cfg, cfg.Args[1:])
	case "decision":
		return runDecision(cfg, cfg.Args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl: unknown command %q\n", cfg.Args[0])
		return 2
	}
}

func runIntake(cfg Config, args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl intake: expected subcommand start, status, draft-scope, or approve-scope")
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
	questions, err := question.List(rootFromConfig(cfg))
	if err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question create: %v\n", err)
		return 1
	}
	id := fmt.Sprintf("q-%d", len(questions)+1)
	if err := question.Create(rootFromConfig(cfg), state.Question{
		ID:     id,
		WorkID: *workID,
		Kind:   *kind,
		Prompt: *prompt,
	}); err != nil {
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl question create: %v\n", err)
		return 1
	}
	writeLine(cfg.Stdout, "Created question %s", id)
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
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl approval: expected subcommand list or answer")
		return 2
	}
	switch args[0] {
	case "list":
		return runApprovalList(cfg, args[1:])
	case "answer":
		return runApprovalAnswer(cfg, args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl approval: unknown subcommand %q\n", args[0])
		return 2
	}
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
	if len(args) == 0 || args[0] != "list" {
		_, _ = fmt.Fprintln(cfg.Stderr, "workctl event: expected subcommand list")
		return 2
	}
	fs := flag.NewFlagSet("event list", flag.ContinueOnError)
	fs.SetOutput(cfg.Stderr)
	jsonOut := fs.Bool("json", false, "")
	if err := fs.Parse(args[1:]); err != nil {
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
