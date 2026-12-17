package fileio

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// MountedEntry 表示持久化到磁盘的一条常驻笔记原位挂载记录。
type MountedEntry struct {
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
}

// NotesFileStore 以 JSON 文件持久化常驻笔记区的原位挂载列表。
type NotesFileStore struct {
	path string
}

// DefaultNotesStorePath returns the cross-platform per-user config file path for persisted notes.
func DefaultNotesStorePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Miora", "notes.json")
}

func NewNotesFileStore(path string) *NotesFileStore {
	return &NotesFileStore{path: path}
}

type notesPayload struct {
	Items []MountedEntry `json:"items"`
}

func (s *NotesFileStore) Load() ([]MountedEntry, error) {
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
	var payload notesPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return payload.Items, nil
}

func (s *NotesFileStore) Save(items []MountedEntry) error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(notesPayload{Items: items}, "", "  ")
	_, err := SaveAtomic(s.path, bytes.NewReader(data))
	return err
}
