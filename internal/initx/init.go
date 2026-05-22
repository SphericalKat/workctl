package initx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sphericalkat/workctl/internal/protocol"
	"github.com/sphericalkat/workctl/internal/state"
	"github.com/sphericalkat/workctl/internal/store"
)

type Options struct {
	TrackWorkctlDir bool
}

func Run(root string, opts Options) error {
	s := store.New(root)
	if err := s.EnsureDirs(); err != nil {
		return err
	}

	lock, err := s.TryLock()
	if err != nil {
		return err
	}
	defer lock.Close()

	if _, err := s.LoadState(); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		config := fmt.Sprintf("track_workctl_dir: %t\n", opts.TrackWorkctlDir)
		if err := os.WriteFile(s.ConfigPath(), []byte(config), 0644); err != nil {
			return fmt.Errorf("writing config: %w", err)
		}

		st := state.State{
			SchemaVersion: "1.0.0",
			Project:       filepath.Base(root),
			InitializedAt: now,
			Config: state.StateConfig{
				TrackWorkctlDir: opts.TrackWorkctlDir,
			},
			Approvals: []state.Approval{},
			Questions: []state.Question{},
			Decisions: []state.Decision{},
			Contracts: []state.Contract{},
			Work:      []state.WorkItem{},
			Gates:     []state.GateRun{},
		}
		if err := s.AppendEvent(state.Event{
			ID:        "evt-init",
			Type:      "repo.initialized",
			Actor:     "workctl",
			CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.SaveState(st); err != nil {
			return err
		}
	}

	if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "protocol", "agent-protocol.md"), []byte(protocol.AgentProtocol), 0644); err != nil {
		return fmt.Errorf("writing protocol: %w", err)
	}
	if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "protocol", "schemas", "state.schema.json"), []byte(protocol.StateSchema), 0644); err != nil {
		return fmt.Errorf("writing state schema: %w", err)
	}
	if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "protocol", "schemas", "event.schema.json"), []byte(protocol.EventSchema), 0644); err != nil {
		return fmt.Errorf("writing event schema: %w", err)
	}
	for name, body := range protocol.RoleSkills {
		if err := os.WriteFile(filepath.Join(s.WorkctlDir(), "skills", name), []byte(body), 0644); err != nil {
			return fmt.Errorf("writing skill %s: %w", name, err)
		}
	}
	return nil
}
