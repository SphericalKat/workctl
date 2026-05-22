package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

const staleLockTTL = 30 * time.Minute

type Lock struct {
	path  string
	token string
}

type lockMetadata struct {
	PID       int    `json:"pid"`
	CreatedAt string `json:"created_at"`
	Token     string `json:"token"`
}

func (s Store) TryLock() (*Lock, error) {
	meta := lockMetadata{
		PID:       os.Getpid(),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Token:     fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UTC().UnixNano()),
	}
	data, err := json.Marshal(meta)
	if err != nil {
		return nil, fmt.Errorf("marshaling lock metadata: %w", err)
	}
	for {
		f, err := os.OpenFile(s.LockPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if errors.Is(err, os.ErrExist) {
			if !staleLock(s.LockPath(), time.Now().UTC()) {
				return nil, fmt.Errorf("state is locked: %s", s.LockPath())
			}
			if err := os.Remove(s.LockPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("removing stale lock: %w", err)
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("creating lock: %w", err)
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			_ = os.Remove(s.LockPath())
			return nil, fmt.Errorf("writing lock metadata: %w", err)
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(s.LockPath())
			return nil, fmt.Errorf("closing lock: %w", err)
		}
		return &Lock{path: s.LockPath(), token: meta.Token}, nil
	}
}

func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	data, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading lock metadata: %w", err)
	}
	var meta lockMetadata
	if err := json.Unmarshal(data, &meta); err == nil && meta.Token != "" && meta.Token != l.token {
		return nil
	}
	return os.Remove(l.path)
}

func staleLock(path string, now time.Time) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var meta lockMetadata
	if err := json.Unmarshal(data, &meta); err == nil && meta.CreatedAt != "" {
		createdAt, err := time.Parse(time.RFC3339, meta.CreatedAt)
		return err == nil && createdAt.Add(staleLockTTL).Before(now)
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.ModTime().Add(staleLockTTL).Before(now)
}
