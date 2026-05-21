package gate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Command struct {
	Name string
	Args []string
	Dir  string
}

func Run(root string, workID string, cmd Command) (state.GateRun, error) {
	if workID == "" {
		return state.GateRun{}, fmt.Errorf("work id is required")
	}
	if cmd.Name == "" {
		return state.GateRun{}, fmt.Errorf("command is required")
	}

	s := store.New(root)
	lock, err := s.TryLock()
	if err != nil {
		return state.GateRun{}, err
	}
	defer lock.Close()

	if err := s.EnsureDirs(); err != nil {
		return state.GateRun{}, err
	}

	started := time.Now().UTC()
	outputPath := filepath.Join(".workctl", "logs", fmt.Sprintf("gate-%s-%s.log", workID, started.Format("20060102T150405.000000000Z")))
	outputFullPath := filepath.Join(root, outputPath)
	output, err := os.Create(outputFullPath)
	if err != nil {
		return state.GateRun{}, fmt.Errorf("creating gate log: %w", err)
	}
	defer output.Close()

	execCmd := exec.Command(cmd.Name, cmd.Args...)
	if cmd.Dir != "" {
		execCmd.Dir = cmd.Dir
	} else {
		execCmd.Dir = root
	}
	execCmd.Stdout = output
	execCmd.Stderr = output

	exitCode := 0
	status := "passed"
	if err := execCmd.Run(); err != nil {
		status = "failed"
		exitCode = 1
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			exitCode = exitError.ExitCode()
		} else {
			return state.GateRun{}, err
		}
	}
	finished := time.Now().UTC()

	run := state.GateRun{
		ID:         fmt.Sprintf("gate-%s-%d", workID, finished.UnixNano()),
		WorkID:     workID,
		Command:    commandString(cmd),
		Dir:        cmd.Dir,
		StartedAt:  started.Format(time.RFC3339),
		FinishedAt: finished.Format(time.RFC3339),
		ExitCode:   exitCode,
		OutputPath: filepath.ToSlash(outputPath),
		Status:     status,
	}

	st, err := s.LoadState()
	if err != nil {
		return state.GateRun{}, err
	}
	st.Gates = append(st.Gates, run)
	if err := s.SaveState(st); err != nil {
		return state.GateRun{}, err
	}
	if err := s.AppendEvent(state.Event{
		ID:        fmt.Sprintf("evt-gate.%s-%s-%d", status, workID, time.Now().UTC().UnixNano()),
		Type:      "gate." + status,
		Actor:     "workctl",
		WorkID:    workID,
		CreatedAt: finished.Format(time.RFC3339),
		Payload: map[string]any{
			"gate_id":     run.ID,
			"work_id":     workID,
			"command":     run.Command,
			"exit_code":   exitCode,
			"output_path": run.OutputPath,
		},
	}); err != nil {
		return state.GateRun{}, err
	}
	return run, nil
}

func commandString(cmd Command) string {
	parts := append([]string{cmd.Name}, cmd.Args...)
	return strings.Join(parts, " ")
}
