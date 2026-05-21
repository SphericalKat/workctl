package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sphericalkat/workctl/internal/state"
)

func (s Store) EnsureDirs() error {
	dirs := []string{
		s.WorkctlDir(),
		filepath.Join(s.WorkctlDir(), "artifacts"),
		filepath.Join(s.WorkctlDir(), "approvals"),
		filepath.Join(s.WorkctlDir(), "questions"),
		filepath.Join(s.WorkctlDir(), "context-packs"),
		filepath.Join(s.WorkctlDir(), "logs"),
		filepath.Join(s.WorkctlDir(), "protocol", "schemas"),
		filepath.Join(s.WorkctlDir(), "skills"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	return nil
}

func (s Store) LoadState() (state.State, error) {
	data, err := os.ReadFile(s.StatePath())
	if err != nil {
		return state.State{}, fmt.Errorf("reading state: %w", err)
	}
	var st state.State
	if err := json.Unmarshal(data, &st); err != nil {
		return state.State{}, fmt.Errorf("parsing state: %w", err)
	}
	return st, nil
}

func (s Store) SaveState(st state.State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling state: %w", err)
	}
	data = append(data, '\n')
	tmp := s.StatePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("writing temp state: %w", err)
	}
	if err := os.Rename(tmp, s.StatePath()); err != nil {
		return fmt.Errorf("renaming state: %w", err)
	}
	return nil
}

func (s Store) AppendEvent(evt state.Event) error {
	f, err := os.OpenFile(s.EventsPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("opening events: %w", err)
	}
	defer f.Close()
	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("marshaling event: %w", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("writing event: %w", err)
	}
	return nil
}

func (s Store) LoadEvents() ([]state.Event, error) {
	f, err := os.Open(s.EventsPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("opening events: %w", err)
	}
	defer f.Close()
	var events []state.Event
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var evt state.Event
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			return nil, fmt.Errorf("parsing event: %w", err)
		}
		events = append(events, evt)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading events: %w", err)
	}
	return events, nil
}
