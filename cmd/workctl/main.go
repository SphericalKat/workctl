package main

import (
	"os"

	"github.com/sphericalkat/workctl/internal/cli"
)

func main() {
	os.Exit(cli.Run(cli.Config{
		Args:   os.Args[1:],
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}))
}
