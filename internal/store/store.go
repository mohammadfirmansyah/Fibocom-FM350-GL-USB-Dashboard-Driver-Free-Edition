// Package store provides crash-safe JSON persistence.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var mu sync.Mutex

// Save writes v as indented JSON atomically (temp file + rename), keeping a
// ".bak" copy of the previous version.
func Save(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path + ".bak")
		_ = os.Rename(path, path+".bak")
	}
	return os.Rename(tmp, path)
}

// Load reads JSON into v, falling back to the ".bak" copy when the main file
// is missing or corrupt. Returns os.ErrNotExist when neither exists.
func Load(path string, v any) error {
	mu.Lock()
	defer mu.Unlock()
	var firstErr error
	for _, p := range []string{path, path + ".bak"} {
		data, err := os.ReadFile(p)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := json.Unmarshal(data, v); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return nil
	}
	if firstErr == nil {
		firstErr = os.ErrNotExist
	}
	if errors.Is(firstErr, os.ErrNotExist) {
		return os.ErrNotExist
	}
	return firstErr
}
