package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ywxzm03/Miora/internal/fileio"
)

// Store persists user settings.
type Store interface {
	Load() (Settings, error)
	Save(Settings) error
}

// FileStore persists Miora settings in a per-user JSON file.
type FileStore struct {
	path string
}

// DefaultStorePath returns the cross-platform per-user settings file path.
func DefaultStorePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "Miora", "settings.json")
}

// NewFileStore constructs a JSON settings store backed by path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Load reads persisted settings and normalizes missing fields from defaults.
func (s *FileStore) Load() (Settings, error) {
	if s.path == "" {
		return Default(), nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	loaded := Settings{
		General: DefaultGeneral(),
		Updates: DefaultUpdates(),
	}
	if err := json.Unmarshal(data, &loaded); err != nil {
		return Default(), err
	}
	return loaded.Normalized(), nil
}

// Save atomically persists modified settings overrides to disk.
func (s *FileStore) Save(st Settings) error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	norm := st.Normalized()
	overrides := make(map[ActionID]string)
	for _, sp := range shortcutSpecs {
		if norm.IsShortcutModified(sp.ID) {
			overrides[sp.ID] = norm.Shortcut(sp.ID)
		}
	}
	payload := Settings{
		General:   norm.General,
		Updates:   norm.Updates,
		Shortcuts: overrides,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	_, err = fileio.SaveAtomic(s.path, bytes.NewReader(data))
	return err
}
