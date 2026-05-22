package gate

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sphericalkat/workctl/internal/lifecycle"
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
	if err := s.EnsureDirs(); err != nil {
		return state.GateRun{}, err
	}
	if err := requireGateAllowed(s, workID); err != nil {
		return state.GateRun{}, err
	}

	started := time.Now().UTC()
	logsDir := filepath.Join(root, ".workctl", "logs")
	outputName := fmt.Sprintf("gate-%s-%s.log", filenameWorkID(workID), started.Format("20060102T150405.000000000Z"))
	outputFullPath := filepath.Join(logsDir, outputName)
	if !pathWithinDir(logsDir, outputFullPath) {
		return state.GateRun{}, fmt.Errorf("gate log path escapes logs dir")
	}
	outputPath := filepath.Join(".workctl", "logs", outputName)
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

	if err := recordGateRun(s, workID, run, exitCode, status, finished); err != nil {
		return state.GateRun{}, err
	}
	return run, nil
}

func requireGateAllowed(s store.Store, workID string) error {
	lock, err := s.TryLock()
	if err != nil {
		return err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return err
	}
	workIndex := findWorkIndex(st.Work, workID)
	if workIndex < 0 {
		return fmt.Errorf("work item %q not found", workID)
	}
	return lifecycle.GateAllowed(st.Work[workIndex], st)
}

func recordGateRun(s store.Store, workID string, run state.GateRun, exitCode int, status string, finished time.Time) error {
	lock, err := s.TryLock()
	if err != nil {
		return err
	}
	defer lock.Close()

	st, err := s.LoadState()
	if err != nil {
		return err
	}
	workIndex := findWorkIndex(st.Work, workID)
	if workIndex < 0 {
		return fmt.Errorf("work item %q not found", workID)
	}

	st.Gates = append(st.Gates, run)
	if run.Status == "failed" && shouldReturnToImplementing(st.Work[workIndex].Status) {
		st.Work[workIndex].Status = state.WorkImplementing
		st.Work[workIndex].UpdatedAt = finished.Format(time.RFC3339)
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
		return err
	}
	return s.SaveState(st)
}

func findWorkIndex(items []state.WorkItem, id string) int {
	for i, item := range items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

func shouldReturnToImplementing(status state.WorkStatus) bool {
	return status == state.WorkVerifying || status == state.WorkNeedsReview
}

func commandString(cmd Command) string {
	parts := append([]string{cmd.Name}, cmd.Args...)
	for i, part := range parts {
		parts[i] = quoteCommandPart(part)
	}
	return strings.Join(parts, " ")
}

func filenameWorkID(workID string) string {
	if isSafeFilenameToken(workID) {
		return workID
	}
	return "b64-" + base64.RawURLEncoding.EncodeToString([]byte(workID))
}

func isSafeFilenameToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func pathWithinDir(dir string, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func quoteCommandPart(part string) string {
	if isSafeCommandPart(part) {
		return part
	}
	return strconv.Quote(part)
}

func isSafeCommandPart(part string) bool {
	if part == "" {
		return false
	}
	for _, r := range part {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			continue
		}
		switch r {
		case '@', '%', '_', '+', '=', ':', ',', '.', '/', '-':
			continue
		default:
			return false
		}
	}
	return true
}
