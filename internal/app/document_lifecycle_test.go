package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/fileio"
)

func TestLongDocumentHistoryDoesNotCopyWholeText(t *testing.T) {
	h := newHarness(t, nil)
	h.app.outlineDebounce = time.Hour
	path := filepath.Join(t.TempDir(), "long.md")
	text := "# Title\n\n" + strings.Repeat("body text\n\n", 200000)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("initial outline", func() bool {
		tab := h.app.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 1
	})
	tab := h.app.ActiveTab()
	buffer := tab.Editor.Buffer
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 6 {
		buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "x"})
		h.app.SyncTabText(tab)
		if !tab.Dirty.Peek() {
			t.Fatal("edit should mark the document dirty")
		}
		if !buffer.Undo() {
			t.Fatal("edit should be undoable")
		}
		h.app.SyncTabText(tab)
		if tab.Dirty.Peek() {
			t.Fatal("undo should restore the saved document")
		}
		if !buffer.Redo() {
			t.Fatal("undo should be redoable")
		}
		h.app.SyncTabText(tab)
		if !tab.Dirty.Peek() {
			t.Fatal("redo should mark the document dirty")
		}
		buffer.Undo()
		h.app.SyncTabText(tab)
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got >= uint64(len(text)) {
		t.Fatalf("history allocated %d bytes for %d bytes of text", got, len(text))
	}
}

func TestClosingTabReleasesOutlineTimer(t *testing.T) {
	h := newHarness(t, nil)
	h.app.outlineDebounce = time.Hour
	path := filepath.Join(t.TempDir(), "timer.md")
	if err := os.WriteFile(path, []byte("# Title\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("file opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "x"})
	h.app.SyncTabText(tab)
	if !tab.Editor.Buffer.Undo() {
		t.Fatal("edit should be undoable")
	}
	h.app.SyncTabText(tab)
	if tab.outlineTimer == nil {
		t.Fatal("editing should schedule an outline refresh")
	}

	h.app.RequestCloseTab(tab.ID)
	h.waitUntil("tab closed", func() bool { return len(h.app.Tabs.Peek()) == 0 })
	if tab.outlineTimer != nil {
		t.Fatal("closing a tab should release its outline timer")
	}
}

func TestOpensRecreatedPathAfterRename(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.md")
	newPath := filepath.Join(dir, "new.md")
	if err := os.WriteFile(oldPath, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(oldPath)
	h.waitUntil("original file opened", func() bool { return h.app.ActiveTab() != nil })
	original := h.app.ActiveTab()
	h.app.RenameWorkspaceItem(oldPath, filepath.Base(newPath), false)
	h.waitUntil("rename applied", func() bool { return original.Title == "new.md" })
	if err := os.WriteFile(oldPath, []byte("recreated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(oldPath)
	h.waitUntil("recreated file opened in a distinct tab", func() bool { return len(h.app.Tabs.Peek()) == 2 })
	active := h.app.ActiveTab()
	if active == original || active.Title != "old.md" || active.Editor.Buffer.String() != "recreated\n" {
		t.Fatalf("recreated path opened the wrong tab: %q", active.Title)
	}
}

func TestRenameDuringSaveDoesNotRecreateOldPath(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.md")
	newPath := filepath.Join(dir, "new.md")
	if err := os.WriteFile(oldPath, []byte("saved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(oldPath)
	h.waitUntil("file opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "newly "})
	h.app.SyncTabText(tab)
	started, release := make(chan struct{}), make(chan struct{})
	var finish sync.Once
	allowSave := func() { finish.Do(func() { close(release) }) }
	t.Cleanup(allowSave)
	h.app.saveFunc = func(path string, content []byte) (fileio.FileStamp, error) {
		close(started)
		<-release
		return fileio.SaveAtomic(path, bytes.NewReader(content))
	}
	h.app.SaveTab(tab)
	<-started
	h.app.RenameWorkspaceItem(oldPath, filepath.Base(newPath), false)
	// 让旧实现的重命名先落盘，同时允许串行实现等保存结束再改名
	deadline := time.NewTimer(300 * time.Millisecond)
waitForRename:
	for tab.Title == "old.md" {
		select {
		case fn := <-h.posted:
			fn()
		case <-deadline.C:
			break waitForRename
		}
	}
	deadline.Stop()
	allowSave()
	h.waitUntil("save and rename finished", func() bool { return tab.Title == "new.md" && !tab.saving })
	got, err := os.ReadFile(newPath)
	if err != nil || string(got) != "newly saved\n" {
		t.Errorf("renamed file content = %q, err = %v", got, err)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old path reappeared, stat err = %v", err)
	}
}

func TestUndoRestoresMixedLineEndingBaseline(t *testing.T) {
	h := newHarness(t, nil)
	path := filepath.Join(t.TempDir(), "mixed.md")
	const original = "first\r\nsecond\nthird\rlast\n"
	const edited = "first\r\nSECOND\nthird\rlast\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(path)
	h.waitUntil("file opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	buffer := tab.Editor.Buffer
	buffer.Edit(editor.Edit{Start: len("first\n"), End: len("first\nsecond"), Text: "SECOND"})
	h.app.SyncTabText(tab)
	if !tab.Dirty.Peek() {
		t.Fatal("same-length edit should mark the document dirty")
	}
	buffer.Undo()
	h.app.SyncTabText(tab)
	if tab.Dirty.Peek() {
		t.Fatal("undo should restore the mixed line ending baseline")
	}
	buffer.Redo()
	h.app.SyncTabText(tab)
	h.app.SaveTab(tab)
	h.waitUntil("save finished", func() bool { return !tab.saving && !tab.Dirty.Peek() })
	got, err := os.ReadFile(path)
	if err != nil || string(got) != edited {
		t.Fatalf("saved content = %q, err = %v", got, err)
	}
}
