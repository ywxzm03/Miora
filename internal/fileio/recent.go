package fileio

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// RecentFileStore persists recently opened folder paths in a JSON file.
type RecentFileStore struct {
	path string
}

// DefaultRecentStorePath returns the cross-platform per-user config file path for Miora recent folders.
func DefaultRecentStorePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Miora", "recent.json")
}

func NewRecentFileStore(path string) *RecentFileStore {
	return &RecentFileStore{path: path}
}

type recentPayload struct {
	Paths []string `json:"paths,omitempty"`
	Dirs  []string `json:"dirs,omitempty"`
}

// Load reads persisted recent paths. A missing file returns an empty slice and nil error.
func (s *RecentFileStore) Load() ([]string, error) {
	if s.path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var payload recentPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	if len(payload.Paths) > 0 {
		return payload.Paths, nil
	}
	return payload.Dirs, nil
}

// Save atomically persists paths to the JSON store file, creating parent directories if needed.
func (s *RecentFileStore) Save(paths []string) error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(recentPayload{Paths: paths}, "", "  ")
	_, err := SaveAtomic(s.path, bytes.NewReader(data))
	return err
}
