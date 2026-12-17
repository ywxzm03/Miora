package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ywxzm03/Miora/internal/fileio"
)

func TestCreateFolderFromStandaloneFileUsesDialog(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte("# 初始文档"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("open initial file", func() bool { return h.app.ActiveTab() != nil })
	active := h.app.ActiveTab()

	targetParent := t.TempDir()
	h.dialogs.openFolder = targetParent
	h.app.CreateUntitledItemIn("", true)
	h.waitUntil("create top-level directory via dialog", func() bool {
		for _, row := range h.app.NoteRows.Peek() {
			if row.Name == "Untitled" && row.IsDir {
				return true
			}
		}
		return false
	})
	if h.app.ActiveTab() != active {
		t.Fatal("creating a folder changed the active document")
	}
}

func TestCreateUntitledItemInSelectedDirectory(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	nested := filepath.Join(dir, "notes")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	canonNested, err := fileio.CanonicalPath(nested)
	if err != nil {
		t.Fatal(err)
	}
	h.app.OpenFolderPath(dir)
	h.waitUntil("open folder", func() bool {
		for _, row := range h.app.FileRows.Peek() {
			if row.Path == canonNested {
				return true
			}
		}
		return false
	})

	h.app.CreateUntitledItemIn(canonNested, false)
	h.waitUntil("create nested file", func() bool {
		for _, row := range h.app.FileRows.Peek() {
			if row.Name == "Untitled.md" && filepath.Dir(row.Path) == canonNested {
				return true
			}
		}
		return false
	})
}
