package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateFolderFromSingleFileWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte("# 初始文档"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("open initial file", func() bool { return h.app.ActiveTab() != nil })
	active := h.app.ActiveTab()
	if !h.app.workspace.FilesOnly() {
		t.Fatal("expected shallow workspace from opening one file")
	}

	h.app.CreateUntitledItem(true)
	h.waitUntil("create child directory", func() bool {
		for _, row := range h.app.FileRows.Peek() {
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
