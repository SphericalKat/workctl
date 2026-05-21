package store

import "path/filepath"

type Store struct {
	Root string
}

func New(root string) Store {
	return Store{Root: root}
}

func (s Store) WorkctlDir() string { return filepath.Join(s.Root, ".workctl") }
func (s Store) ConfigPath() string { return filepath.Join(s.WorkctlDir(), "config.yaml") }
func (s Store) StatePath() string  { return filepath.Join(s.WorkctlDir(), "state.json") }
func (s Store) EventsPath() string { return filepath.Join(s.WorkctlDir(), "events.jsonl") }
func (s Store) LockPath() string   { return filepath.Join(s.WorkctlDir(), "state.lock") }
