package fileio

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateWorkspaceItemKeepsExistingEntries(t *testing.T) {
	dir := t.TempDir()
	path, err := CreateWorkspaceItem(dir, " 笔记 ", false)
	if err != nil || path != filepath.Join(dir, "笔记.md") {
		t.Fatalf("new Markdown path = %q, err=%v", path, err)
	}
	if err := os.WriteFile(path, []byte("原内容"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateWorkspaceItem(dir, "笔记.md", false); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("duplicate file creation error = %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "原内容" {
		t.Fatalf("existing content changed: %q, %v", data, err)
	}
	if _, err := CreateWorkspaceItem(dir, "归档", true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "归档")); err != nil || !info.IsDir() {
		t.Fatalf("new directory is missing: %v", err)
	}
	if _, err := CreateWorkspaceItem(dir, "../越界", true); !errors.Is(err, ErrInvalidEntryName) {
		t.Fatalf("invalid name error = %v", err)
	}
}
