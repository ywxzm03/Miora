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

	created := false
	h.app.CreateWorkspaceItem("资料", true, func(err error) {
		if err != nil {
			t.Errorf("create folder: %v", err)
		}
		created = true
	})
	h.waitUntil("create child directory", func() bool { return created })
	if h.app.ActiveTab() != active {
		t.Fatal("creating a folder changed the active document")
	}
	for _, row := range h.app.FileRows.Peek() {
		if row.Name == "资料" && row.IsDir {
			return
		}
	}
	t.Fatal("new folder was not visible in the expanded workspace")
}
