package store

import (
	"errors"
	"fmt"
	"os"
)

type Lock struct {
	path string
}

func (s Store) TryLock() (*Lock, error) {
	f, err := os.OpenFile(s.LockPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("state is locked: %s", s.LockPath())
	}
	if err != nil {
		return nil, fmt.Errorf("creating lock: %w", err)
	}
	_ = f.Close()
	return &Lock{path: s.LockPath()}, nil
}

func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	return os.Remove(l.path)
}
