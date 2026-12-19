package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ywxzm03/Miora/internal/fileio"
)

func TestCreateFolderFromStandaloneFileMountsSelectedFolder(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte("# 初始文档"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("open initial file", func() bool { return h.app.ActiveTab() != nil })
	active := h.app.ActiveTab()

	selected := filepath.Join(t.TempDir(), "Finder 新建的文件夹")
	if err := os.Mkdir(selected, 0o755); err != nil {
		t.Fatal(err)
	}
	canonSelected, err := fileio.CanonicalPath(selected)
	if err != nil {
		t.Fatal(err)
	}
	h.dialogs.openFolder = selected
	h.app.CreateUntitledItemIn("", true)
	h.waitUntil("mount folder from dialog", func() bool {
		return len(h.app.NoteRows.Peek()) > 0
	})
	row := h.app.NoteRows.Peek()[0]
	if !row.IsDir || row.Path != canonSelected {
		t.Fatalf("mounted folder = %q, want selected folder %q", row.Path, canonSelected)
	}
	if entries, err := os.ReadDir(selected); err != nil || len(entries) != 0 {
		t.Fatalf("selected folder contents = %v, error = %v, want empty folder", entries, err)
	}
	if got := h.app.RenamingPath.Peek(); got != "" {
		t.Fatalf("renaming path = %q, want to keep the name chosen in the dialog", got)
	}
	if h.app.ActiveTab() != active {
		t.Fatal("creating a folder changed the active document")
	}
}

func TestFileDraftAppearsInSelectedDirectory(t *testing.T) {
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
	h.waitUntil("show nested draft", func() bool {
		for _, row := range h.app.FileRows.Peek() {
			if row.IsDraft && row.Name == "Untitled.md" && filepath.Dir(row.Path) == canonNested {
				return true
			}
		}
		return false
	})
}
