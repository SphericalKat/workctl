package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/sphericalkat/workctl/internal/decision"
	"github.com/sphericalkat/workctl/internal/initx"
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
	case "decision":
		return runDecision(cfg, cfg.Args[1:])
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl: unknown command %q\n", cfg.Args[0])
		return 2
	}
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
