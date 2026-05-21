package cli

import (
	"fmt"
	"io"

	"github.com/sphericalkat/workctl/internal/initx"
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
	default:
		_, _ = fmt.Fprintf(cfg.Stderr, "workctl: unknown command %q\n", cfg.Args[0])
		return 2
	}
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
