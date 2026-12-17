package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/mdxeditor"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/settings"
	"github.com/ywxzm03/Miora/internal/workspace"
)

type fakeDialogs struct {
	mu              sync.Mutex
	openFiles       []string
	openFolder      string
	saveFile        string
	unsavedChoice   ConfirmChoice
	overwriteChoice ConfirmChoice
	unsavedCalls    [][]string
}

func (d *fakeDialogs) OpenFiles(context.Context) ([]string, error) { return d.openFiles, nil }
func (d *fakeDialogs) OpenFolder(context.Context) (string, error)  { return d.openFolder, nil }
func (d *fakeDialogs) SaveFile(context.Context, SaveDialogOptions) (string, error) {
	return d.saveFile, nil
}
func (d *fakeDialogs) ConfirmUnsaved(_ context.Context, titles []string) (ConfirmChoice, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.unsavedCalls = append(d.unsavedCalls, append([]string(nil), titles...))
	return d.unsavedChoice, nil
}
func (d *fakeDialogs) ConfirmOverwrite(context.Context, string) (ConfirmChoice, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.overwriteChoice, nil
}
func (d *fakeDialogs) setUnsavedChoice(c ConfirmChoice) {
	d.mu.Lock()
	d.unsavedChoice = c
	d.mu.Unlock()
}
func (d *fakeDialogs) unsavedCallCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.unsavedCalls)
}

type fakeWatchHandle struct {
	closed atomic.Bool
}

func (h *fakeWatchHandle) Close() error {
	h.closed.Store(true)
	return nil
}

type fakeWatcher struct {
	mu       sync.Mutex
	handlers map[string]func(WatchEvent)
	handles  map[string]*fakeWatchHandle
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{
		handlers: make(map[string]func(WatchEvent)),
		handles:  make(map[string]*fakeWatchHandle),
	}
}

func (w *fakeWatcher) WatchDir(dir string, onEvent func(WatchEvent)) (WatchHandle, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	h := &fakeWatchHandle{}
	w.handlers[dir] = onEvent
	w.handles[dir] = h
	return h, nil
}

func (w *fakeWatcher) emit(dir string) {
	w.mu.Lock()
	fn := w.handlers[dir]
	w.mu.Unlock()
	if fn != nil {
		fn(WatchEvent{DirPath: dir})
	}
}

type testHarness struct {
	t       *testing.T
	app     *App
	dialogs *fakeDialogs
	watcher *fakeWatcher
	posted  chan func()
}

func newHarness(t *testing.T, recent RecentStore) *testHarness {
	t.Helper()
	posted := make(chan func(), 128)
	d := &fakeDialogs{}
	w := newFakeWatcher()
	a := New(Config{
		Dialogs:         d,
		Watcher:         w,
		Recent:          recent,
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(func() { a.Shutdown() })
	return &testHarness{
		t:       t,
		app:     a,
		dialogs: d,
		watcher: w,
		posted:  posted,
	}
}

func (h *testHarness) waitUntil(desc string, cond func() bool) {
	h.t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		if cond() {
			return
		}
		select {
		case fn := <-h.posted:
			fn()
		case <-deadline:
			h.t.Fatalf("timed out waiting for %s", desc)
		}
	}
}

func TestOpenFileDeduplicatesCanonicalPath(t *testing.T) {
	h := newHarness(t, nil)
	dir := filepath.Join(t.TempDir(), "CSAPP")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Chapter-01.md")
	sibling := filepath.Join(dir, "Chapter-02.md")
	if err := os.WriteFile(path, []byte("# Intro\n\nhello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sibling, []byte("# Ch2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(dir, "link.md")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
	} else {
		link = path
	}

	h.app.OpenFile(path)
	h.waitUntil("first open", func() bool { return len(h.app.Tabs.Peek()) == 1 })
	h.waitUntil("initial outline", func() bool {
		tab := h.app.ActiveTab()
		return tab != nil && len(tab.Outline.Peek().Items) == 1
	})

	if h.app.SidebarMode.Peek() != SidebarFiles {
		t.Fatalf("single-file open should stay on SidebarFiles, got %v", h.app.SidebarMode.Peek())
	}
	rows := h.app.TempRows.Peek()
	if len(rows) != 1 || rows[0].IsDir || rows[0].Name != "Chapter-01.md" {
		t.Fatalf("expected single file mounted in TempRows, got %+v", rows)
	}

	h.app.OpenFile(link)
	time.Sleep(20 * time.Millisecond)
	for len(h.posted) > 0 {
		(<-h.posted)()
	}
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatalf("duplicate tab created: got %d", len(h.app.Tabs.Peek()))
	}
	if !h.app.HasRoots.Peek() {
		t.Fatalf("expected HasRoots=true after OpenFile")
	}
}

func TestOpenFolderAndPathsAppendWithoutClosingTabs(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	fileA := filepath.Join(dirA, "a.md")
	fileB := filepath.Join(dirB, "b.md")
	if err := os.WriteFile(fileA, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	canonDirA, _ := fileio.CanonicalPath(dirA)
	canonDirB, _ := fileio.CanonicalPath(dirB)
	canonA, _ := fileio.CanonicalPath(fileA)
	canonB, _ := fileio.CanonicalPath(fileB)

	h := newHarness(t, nil)
	h.app.OpenFolderPath(dirA)
	h.app.OpenFile(fileA)
	h.waitUntil("first tab", func() bool { return len(h.app.Tabs.Peek()) == 1 })

	kept := h.app.TabByID(canonA)
	kept.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "edited "})
	h.app.SyncTabText(kept)

	// 打开第二个文件夹追加到临时区且不关闭已有标签
	h.app.OpenFolderPath(dirB)
	if got := len(h.app.Tabs.Peek()); got != 1 || h.app.ActiveTab() != kept {
		t.Fatalf("opening another folder should preserve tabs: count=%d active=%v", got, h.app.ActiveTab())
	}
	if _, _, _, ok := h.app.RootForPath(canonDirA); !ok {
		t.Fatal("dirA should remain mounted in temp section")
	}
	if _, _, _, ok := h.app.RootForPath(canonDirB); !ok {
		t.Fatal("dirB should be appended to temp section")
	}

	// OpenPaths / OpenFilesDialog 追加文件且保留既有编辑态标签
	h.dialogs.openFiles = []string{fileB}
	h.app.OpenFilesDialog()
	h.waitUntil("second tab appended", func() bool {
		return len(h.app.Tabs.Peek()) == 2 && h.app.ActiveTab() != nil && h.app.ActiveTab().Path == canonB
	})
	if kept.Editor.Buffer.String() != "edited # A\n" {
		t.Fatalf("existing tab text lost: %q", kept.Editor.Buffer.String())
	}
}

func TestMountLoadedTabRemapsReadCompletedBeforeRename(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "draft.md")
	newPath := filepath.Join(dir, "final.md")
	content := []byte("# Final\n")
	if err := os.WriteFile(oldPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.OpenFile(oldPath)
	var completeRead func()
	select {
	case completeRead = <-h.posted:
	case <-time.After(2 * time.Second):
		t.Fatal("file read did not finish")
	}
	h.app.RenameWorkspaceItem(oldPath, filepath.Base(newPath), false)
	h.waitUntil("rename finished", func() bool { return len(h.app.renames) == 0 })
	newCanon, err := fileio.CanonicalPath(newPath)
	if err != nil {
		t.Fatal(err)
	}
	completeRead()
	h.waitUntil("renamed file opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	if tab.ID != newCanon || tab.Title != "final.md" || tab.Editor.Buffer.String() != string(content) {
		t.Fatalf("late read mounted as %q with content %q, want %s", tab.ID, tab.Editor.Buffer.String(), newCanon)
	}
	if len(h.app.opening) != 0 {
		t.Fatal("completed read was retained")
	}
}

func TestImmersiveModeUpdatesWindowButtons(t *testing.T) {
	var hidden []bool
	a := New(Config{
		SetWindowButtonsHidden: func(value bool) {
			hidden = append(hidden, value)
		},
	})
	t.Cleanup(a.Shutdown)
	a.ActiveTabID.Set("tab")

	a.ToggleImmersiveMode()
	a.ToggleImmersiveMode()

	if len(hidden) != 2 || !hidden[0] || hidden[1] {
		t.Fatalf("window button visibility changes = %v, want [true false]", hidden)
	}
}

func TestTypewriterModeToggleOutsideImmersive(t *testing.T) {
	a := New(Config{})
	t.Cleanup(a.Shutdown)
	a.ActiveTabID.Set("tab")

	a.ToggleTypewriterMode()
	if !a.TypewriterMode.Peek() {
		t.Fatal("typewriter mode should turn on outside immersive mode")
	}
	if got := a.StatusMessage.Peek(); got != "已开启打字机模式" {
		t.Fatalf("status = %q", got)
	}

	a.ToggleTypewriterMode()
	if a.TypewriterMode.Peek() || a.StatusMessage.Peek() != "已关闭打字机模式" {
		t.Fatalf("typewriter mode did not turn off: %q", a.StatusMessage.Peek())
	}

	a.ToggleImmersiveMode()
	a.ToggleTypewriterMode()
	if !a.TypewriterMode.Peek() || a.StatusMessage.Peek() != "已开启打字机模式" {
		t.Fatalf("immersive mode did not turn on typewriter mode: %q", a.StatusMessage.Peek())
	}
}

func TestOpenFolderAndSearchFilter(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	deep := filepath.Join(dir, "CSAPP", "Chapter-08.md")
	if err := os.MkdirAll(filepath.Dir(deep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deep, []byte("# 异常\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFolderPath(dir)
	if h.app.SidebarMode.Peek() != SidebarFiles {
		t.Fatalf("OpenFolder should switch to SidebarFiles")
	}

	h.app.SetSearchQuery("chapter-08")
	h.waitUntil("background scan updates filtered FileRows", func() bool {
		rows := h.app.FileRows.Peek()
		return len(rows) == 1 && rows[0].Name == "Chapter-08.md"
	})

	h.app.ToggleSidebarMode()
	if h.app.SidebarMode.Peek() != SidebarOutline || h.app.SearchQuery.Peek() != "" {
		t.Fatalf("ToggleSidebarMode should switch panel and clear search query")
	}
}

func TestSaveAsyncRaceKeepsDirtyAndUndoClears(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("hello\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	h.app.saveFunc = func(p string, content []byte) (fileio.FileStamp, error) {
		close(started)
		<-release
		return fileio.SaveAtomic(p, bytes.NewReader(content))
	}

	h.app.OpenFile(path)
	h.waitUntil("tab opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	tab.Editor.Buffer.Edit(editor.Edit{Start: 5, End: 5, Text: " world"})
	h.app.SyncTabText(tab)
	if !tab.Dirty.Peek() {
		t.Fatalf("expected Dirty=true after edit")
	}

	h.app.SaveTab(tab)
	<-started

	// Edit again while async save is in flight.
	tab.Editor.Buffer.Edit(editor.Edit{Start: 11, End: 11, Text: "!"})
	h.app.SyncTabText(tab)

	close(release)
	h.waitUntil("save finished", func() bool { return !tab.saving })

	// Because user typed "!" during save, Dirty MUST remain true.
	if !tab.Dirty.Peek() {
		t.Fatalf("expected Dirty=true because edit happened during async save")
	}

	// Undoing "!" returns buffer to exact saved bytes -> Dirty MUST clear.
	tab.Editor.Buffer.Undo()
	h.app.SyncTabText(tab)
	if tab.Dirty.Peek() {
		t.Fatalf("expected Dirty=false after undoing back to written snapshot")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello world\r\n" {
		t.Fatalf("disk content = %q, want CRLF preserved %q", string(got), "hello world\r\n")
	}
}

func TestSaveSerializesPendingSaves(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "serial.md")
	if err := os.WriteFile(path, []byte("v0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var active atomic.Int32
	var maxConcurrent atomic.Int32
	var calls atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})

	h.app.saveFunc = func(p string, content []byte) (fileio.FileStamp, error) {
		cur := active.Add(1)
		defer active.Add(-1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		if calls.Add(1) == 1 {
			close(firstStarted)
			<-releaseFirst
		}
		return fileio.SaveAtomic(p, bytes.NewReader(content))
	}

	h.app.OpenFile(path)
	h.waitUntil("open", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 2, Text: "v1"})
	h.app.SyncTabText(tab)
	h.app.SaveTab(tab)
	<-firstStarted

	tab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 2, Text: "v2"})
	h.app.SyncTabText(tab)
	h.app.SaveTab(tab)
	if !tab.pendingSave {
		t.Fatalf("expected pendingSave=true while first save is active")
	}

	close(releaseFirst)
	h.waitUntil("both saves done", func() bool { return calls.Load() == 2 && !tab.saving && !tab.Dirty.Peek() })

	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent saves = %d, want 1", maxConcurrent.Load())
	}
	got, _ := os.ReadFile(path)
	if string(got) != "v2\n" {
		t.Fatalf("final disk content = %q, want %q", string(got), "v2\n")
	}
}

func TestExternalModifyCleanReloadAndDirtyConflict(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	cleanPath := filepath.Join(dir, "clean.md")
	dirtyPath := filepath.Join(dir, "dirty.md")
	if err := os.WriteFile(cleanPath, []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dirtyPath, []byte("# Mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFile(cleanPath)
	h.waitUntil("clean tab opened", func() bool { return len(h.app.Tabs.Peek()) == 1 })
	h.app.OpenFile(dirtyPath)
	h.waitUntil("two tabs opened", func() bool { return len(h.app.Tabs.Peek()) == 2 })

	cleanTab := h.app.Tabs.Peek()[0]
	dirtyTab := h.app.Tabs.Peek()[1]
	dirtyTab.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "unsaved "})
	h.app.SyncTabText(dirtyTab)

	// Modify both files externally on disk.
	if err := os.WriteFile(cleanPath, []byte("# Reloaded\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dirtyPath, []byte("# External\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	watchDir := filepath.Dir(cleanTab.Path)
	h.watcher.emit(watchDir)

	h.waitUntil("clean reloaded & dirty conflicted", func() bool {
		return cleanTab.Editor.Buffer.String() == "# Reloaded\n" && dirtyTab.Conflict.Peek() == ConflictChanged
	})

	if cleanTab.Dirty.Peek() {
		t.Fatalf("clean reloaded tab must not be dirty")
	}
	if dirtyTab.Editor.Buffer.String() != "unsaved # Mine\n" {
		t.Fatalf("dirty tab memory content overwritten: %q", dirtyTab.Editor.Buffer.String())
	}

	// Delete clean file on disk -> ConflictDeleted and Dirty=true.
	if err := os.Remove(cleanTab.Path); err != nil {
		t.Fatal(err)
	}
	h.watcher.emit(watchDir)
	h.waitUntil("deleted conflict", func() bool {
		return cleanTab.Conflict.Peek() == ConflictDeleted && cleanTab.Dirty.Peek()
	})
}

func TestCloseDirtyTabCancelSaveDiscard(t *testing.T) {
	h := newHarness(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "close.md")
	if err := os.WriteFile(path, []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFile(path)
	h.waitUntil("opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	watchDir := filepath.Dir(tab.Path)

	tab.Editor.Buffer.Edit(editor.Edit{Start: 4, End: 4, Text: " edited"})
	h.app.SyncTabText(tab)

	// 1) Cancel keeps tab open.
	h.dialogs.setUnsavedChoice(ChoiceCancel)
	h.app.RequestCloseTab(tab.ID)
	h.waitUntil("cancel called", func() bool { return h.dialogs.unsavedCallCount() == 1 })
	time.Sleep(15 * time.Millisecond)
	for len(h.posted) > 0 {
		(<-h.posted)()
	}
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatalf("Cancel should keep tab open")
	}

	// 2) Save choice with failing write keeps tab open.
	h.dialogs.setUnsavedChoice(ChoiceSave)
	h.app.saveFunc = func(string, []byte) (fileio.FileStamp, error) {
		return fileio.FileStamp{}, errors.New("disk full")
	}
	h.app.RequestCloseTab(tab.ID)
	h.waitUntil("failed save toast", func() bool { return h.dialogs.unsavedCallCount() == 2 && !tab.saving && h.app.StatusSeq.Peek() > 0 })
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatalf("failed save must not close tab")
	}

	// 3) Save choice succeeding writes file, closes tab, and releases watch handle.
	h.app.saveFunc = nil
	h.app.RequestCloseTab(tab.ID)
	h.waitUntil("tab closed after save", func() bool { return len(h.app.Tabs.Peek()) == 0 })

	got, _ := os.ReadFile(path)
	if string(got) != "base edited\n" {
		t.Fatalf("saved disk content = %q", string(got))
	}
	if !h.watcher.handles[watchDir].closed.Load() {
		t.Fatalf("directory watcher handle was not closed when last tab closed")
	}

	// 4) Discard closes without writing disk.
	h.app.OpenFile(path)
	h.waitUntil("reopened", func() bool { return h.app.ActiveTab() != nil })
	tab2 := h.app.ActiveTab()
	tab2.Editor.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "discard me "})
	h.app.SyncTabText(tab2)

	h.dialogs.setUnsavedChoice(ChoiceDiscard)
	h.app.RequestCloseTab(tab2.ID)
	h.waitUntil("discard closed", func() bool { return len(h.app.Tabs.Peek()) == 0 })

	got2, _ := os.ReadFile(path)
	if string(got2) != "base edited\n" {
		t.Fatalf("discard should not modify disk, got %q", string(got2))
	}
}

type memRecentStore struct {
	mu   sync.Mutex
	dirs []string
}

func (m *memRecentStore) Load() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.dirs...), nil
}

func (m *memRecentStore) Save(dirs []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dirs = append([]string(nil), dirs...)
	return nil
}

func TestRecentItemsRecordsFoldersAndFiles(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "FolderA")
	dirB := filepath.Join(root, "FolderB")
	if err := os.MkdirAll(dirA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(dirA, "a.md")
	if err := os.WriteFile(fileA, []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	canonFileA, _ := fileio.CanonicalPath(fileA)
	canonA, _ := fileio.CanonicalPath(dirA)
	canonB, _ := fileio.CanonicalPath(dirB)

	h := newHarness(t, &memRecentStore{})

	h.app.OpenPaths([]string{fileA}, true)
	h.waitUntil("open file", func() bool { return len(h.app.Tabs.Peek()) == 1 })
	got := h.app.RecentItems.Peek()
	if len(got) != 1 || got[0].Path != canonFileA || got[0].IsDir {
		t.Fatalf("RecentItems after OpenPaths file = %+v, want file %s", got, canonFileA)
	}

	h.app.OpenFolderPath(dirB)
	got = h.app.RecentItems.Peek()
	if len(got) != 2 || got[0].Path != canonB || !got[0].IsDir || got[1].Path != canonFileA {
		t.Fatalf("RecentItems after OpenFolder B = %+v", got)
	}
	h.app.OpenFolderPath(dirA)
	got = h.app.RecentItems.Peek()
	if len(got) != 3 || got[0].Path != canonA {
		t.Fatalf("RecentItems after OpenFolder A = %+v", got)
	}

	// Cap at maxRecentItems.
	extra := make([]string, maxRecentItems+2)
	for i := range extra {
		d := filepath.Join(root, "Extra"+string(rune('A'+i)))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		canon, _ := fileio.CanonicalPath(d)
		extra[i] = canon
		h.app.OpenFolderPath(d)
	}
	got = h.app.RecentItems.Peek()
	if len(got) != maxRecentItems {
		t.Fatalf("RecentItems len = %d, want %d", len(got), maxRecentItems)
	}
	if got[0].Path != extra[len(extra)-1] {
		t.Fatalf("RecentItems[0] = %q, want %q", got[0].Path, extra[len(extra)-1])
	}

	preloaded := &memRecentStore{dirs: append([]string{canonA, canonFileA}, extra...)}
	a2 := New(Config{Recent: preloaded, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a2.Shutdown() })
	if got2 := a2.RecentItems.Peek(); len(got2) != maxRecentItems {
		t.Fatalf("startup RecentItems len = %d, want %d", len(got2), maxRecentItems)
	}
}

func TestNotesPersistAcrossRestartAndTempClears(t *testing.T) {
	base := t.TempDir()
	noteDir := filepath.Join(base, "MyNotes")
	tempDir := filepath.Join(base, "Scratch")
	for _, d := range []string{noteDir, tempDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	notesStore := fileio.NewNotesFileStore(filepath.Join(base, "notes.json"))
	posted := make(chan func(), 64)
	a1 := New(Config{
		Notes:           notesStore,
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(a1.Shutdown)

	a1.OpenFolderPath(tempDir)
	a1.ImportPath(noteDir)
	if a1.notesSaveDone != nil {
		<-a1.notesSaveDone
	}
	if len(a1.NoteRows.Peek()) != 1 || len(a1.TempRows.Peek()) != 1 {
		t.Fatalf("expected 1 note and 1 temp row, got notes=%d temp=%d", len(a1.NoteRows.Peek()), len(a1.TempRows.Peek()))
	}

	// 重启后仅恢复常驻笔记，临时区清空
	a2 := New(Config{Notes: notesStore, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(a2.Shutdown)
	if len(a2.NoteRows.Peek()) != 1 || a2.NoteRows.Peek()[0].Name != "MyNotes" || a2.NoteRows.Peek()[0].Section != workspace.SectionNotes {
		t.Fatalf("restarted NoteRows = %+v", a2.NoteRows.Peek())
	}
	if len(a2.TempRows.Peek()) != 0 {
		t.Fatalf("restarted TempRows should be empty, got %+v", a2.TempRows.Peek())
	}
}

func TestCreateItemWithDialogRespectsPersistNewItems(t *testing.T) {
	base := t.TempDir()
	noteFile := filepath.Join(base, "persisted.md")
	tempFile := filepath.Join(base, "ephemeral.md")

	h := newHarness(t, nil)
	h.dialogs.saveFile = noteFile
	h.app.CreateItemWithDialog(false)
	h.waitUntil("persisted file mounted in notes", func() bool {
		return len(h.app.NoteRows.Peek()) == 1 && h.app.ActiveTab() != nil
	})
	if len(h.app.TempRows.Peek()) != 0 {
		t.Fatalf("expected file in notes when PersistNewItems=true, temp=%+v", h.app.TempRows.Peek())
	}

	h.app.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.PersistNewItems = false })
	h.dialogs.saveFile = tempFile
	h.app.CreateItemWithDialog(false)
	h.waitUntil("ephemeral file mounted in temp", func() bool {
		return len(h.app.TempRows.Peek()) == 1 && h.app.TempRows.Peek()[0].Name == "ephemeral.md"
	})
}

func TestSetCodeBlockLanguageUpdatesBufferAndDirty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snippet.md")
	orig := "# Demo\n\n```go\nfmt.Println(1)\n```\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, nil)
	h.app.OpenFile(path)
	h.waitUntil("tab open", func() bool { return h.app.ActiveTab() != nil })

	tab := h.app.ActiveTab()
	if !h.app.SetCodeBlockLanguage(tab, 3, "rust") {
		t.Fatalf("expected fenced code block language update to succeed")
	}
	want := "# Demo\n\n```rust\nfmt.Println(1)\n```\n"
	if got := tab.Editor.Buffer.Snapshot().String(); got != want {
		t.Fatalf("buffer = %q, want %q", got, want)
	}
	if !tab.Dirty.Peek() {
		t.Fatalf("expected tab.Dirty=true after switching language")
	}

	// Switching back to original language clears Dirty cleanly.
	if !h.app.SetCodeBlockLanguage(tab, 3, "go") {
		t.Fatalf("expected revert to go to succeed")
	}
	if tab.Dirty.Peek() {
		t.Fatalf("expected tab.Dirty=false after reverting to original language")
	}
}
