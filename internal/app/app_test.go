package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/fileio"
)

type fakeDialogs struct {
	mu              sync.Mutex
	openFiles       []string
	openFolder      string
	unsavedChoice   ConfirmChoice
	overwriteChoice ConfirmChoice
	unsavedCalls    [][]string
}

func (d *fakeDialogs) OpenFiles(context.Context) ([]string, error) { return d.openFiles, nil }
func (d *fakeDialogs) OpenFolder(context.Context) (string, error)  { return d.openFolder, nil }
func (d *fakeDialogs) ConfirmUnsaved(_ context.Context, titles []string) (ConfirmChoice, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cp := append([]string(nil), titles...)
	d.unsavedCalls = append(d.unsavedCalls, cp)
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

func newHarness(t *testing.T) *testHarness {
	t.Helper()
	posted := make(chan func(), 128)
	d := &fakeDialogs{}
	w := newFakeWatcher()
	a := New(Config{
		Dialogs:         d,
		Watcher:         w,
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
	h := newHarness(t)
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
		t.Fatalf("single-file open should stay on SidebarFiles to show parent dir and sibling md files, got %v", h.app.SidebarMode.Peek())
	}
	rows := h.app.FileRows.Peek()
	if len(rows) < 3 || !rows[0].IsDir || rows[0].Name != "CSAPP" {
		t.Fatalf("expected parent dir CSAPP and sibling md files in FileRows, got %+v", rows)
	}
	for _, r := range rows[1:] {
		if r.IsDir {
			t.Fatalf("single-file parent view should list sibling md files only, got dir %q", r.Name)
		}
	}

	h.app.OpenFile(link)
	// Drain any posted callback if spawned; tab count must stay 1.
	time.Sleep(20 * time.Millisecond)
	for len(h.posted) > 0 {
		(<-h.posted)()
	}
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatalf("duplicate tab created: got %d", len(h.app.Tabs.Peek()))
	}
	if h.app.WorkspaceRoot.Peek() == "" {
		t.Fatalf("expected WorkspaceRoot to be populated after OpenFile")
	}
}

func TestOpenFolderAndSearchFilter(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	deep := filepath.Join(dir, "CSAPP", "Chapter-08.md")
	if err := os.MkdirAll(filepath.Dir(deep), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(deep, []byte("# 异常\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFolderPath(dir)
	h.waitUntil("background scan applied", func() bool {
		return len(h.app.Workspace.FlatFiles) == 1
	})
	if h.app.SidebarMode.Peek() != SidebarFiles {
		t.Fatalf("OpenFolder should switch to SidebarFiles")
	}

	h.app.SetSearchQuery("chapter-08")
	rows := h.app.FileRows.Peek()
	if len(rows) != 1 || rows[0].Name != "Chapter-08.md" {
		t.Fatalf("filtered FileRows = %+v", rows)
	}

	h.app.ToggleSidebarMode()
	if h.app.SidebarMode.Peek() != SidebarOutline || h.app.SearchQuery.Peek() != "" {
		t.Fatalf("ToggleSidebarMode should switch panel and clear search query")
	}
}

func TestSaveAsyncRaceKeepsDirtyAndUndoClears(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("hello\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	h.app.SaveFunc = func(p string, snap editor.Snapshot, _ fileio.FileStamp) (fileio.FileStamp, error) {
		close(started)
		<-release
		r, w := io.Pipe()
		go func() {
			_, err := snap.WriteTo(w)
			_ = w.CloseWithError(err)
		}()
		return fileio.SaveAtomic(p, r)
	}

	h.app.OpenFile(path)
	h.waitUntil("tab opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	// First edit -> dirty becomes true.
	tab.Buffer.Edit(editor.Edit{Start: 5, End: 5, Text: " world"})
	h.app.SyncTabText(tab)
	if !tab.Dirty.Peek() {
		t.Fatalf("expected Dirty=true after edit")
	}

	// Start async save and wait until save goroutine has captured the snapshot.
	h.app.SaveTab(tab)
	<-started

	// Edit again while async save is in flight.
	tab.Buffer.Edit(editor.Edit{Start: 11, End: 11, Text: "!"})
	h.app.SyncTabText(tab)

	// Finish the first save.
	close(release)
	h.waitUntil("save finished", func() bool { return !tab.Saving })

	// Because user typed "!" during save, Dirty MUST remain true.
	if !tab.Dirty.Peek() {
		t.Fatalf("expected Dirty=true because edit happened during async save")
	}

	// Undoing "!" returns buffer to exact saved bytes -> Dirty MUST clear.
	tab.Buffer.Undo()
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
	h := newHarness(t)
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

	h.app.SaveFunc = func(p string, snap editor.Snapshot, _ fileio.FileStamp) (fileio.FileStamp, error) {
		cur := active.Add(1)
		defer active.Add(-1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		n := calls.Add(1)
		if n == 1 {
			close(firstStarted)
			<-releaseFirst
		}
		r, w := io.Pipe()
		go func() {
			_, err := snap.WriteTo(w)
			_ = w.CloseWithError(err)
		}()
		return fileio.SaveAtomic(p, r)
	}

	h.app.OpenFile(path)
	h.waitUntil("open", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	tab.Buffer.Edit(editor.Edit{Start: 0, End: 2, Text: "v1"})
	h.app.SyncTabText(tab)
	h.app.SaveTab(tab)
	<-firstStarted

	tab.Buffer.Edit(editor.Edit{Start: 0, End: 2, Text: "v2"})
	h.app.SyncTabText(tab)
	h.app.SaveTab(tab)
	if !tab.PendingSave {
		t.Fatalf("expected PendingSave=true while first save is active")
	}

	close(releaseFirst)
	h.waitUntil("both saves done", func() bool { return calls.Load() == 2 && !tab.Saving && !tab.Dirty.Peek() })

	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent saves = %d, want 1", maxConcurrent.Load())
	}
	got, _ := os.ReadFile(path)
	if string(got) != "v2\n" {
		t.Fatalf("final disk content = %q, want %q", string(got), "v2\n")
	}
}

func TestExternalModifyCleanReloadAndDirtyConflict(t *testing.T) {
	h := newHarness(t)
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
	dirtyTab.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "unsaved "})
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
		return cleanTab.Buffer.String() == "# Reloaded\n" && dirtyTab.Conflict.Peek() == ConflictChanged
	})

	if cleanTab.Dirty.Peek() {
		t.Fatalf("clean reloaded tab must not be dirty")
	}
	if dirtyTab.Buffer.String() != "unsaved # Mine\n" {
		t.Fatalf("dirty tab memory content overwritten: %q", dirtyTab.Buffer.String())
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
	h := newHarness(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "close.md")
	if err := os.WriteFile(path, []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFile(path)
	h.waitUntil("opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()
	watchDir := filepath.Dir(tab.Path)

	tab.Buffer.Edit(editor.Edit{Start: 4, End: 4, Text: " edited"})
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
	h.app.SaveFunc = func(string, editor.Snapshot, fileio.FileStamp) (fileio.FileStamp, error) {
		return fileio.FileStamp{}, errors.New("disk full")
	}
	h.app.RequestCloseTab(tab.ID)
	h.waitUntil("failed save toast", func() bool { return h.dialogs.unsavedCallCount() == 2 && !tab.Saving && h.app.StatusSeq.Peek() > 0 })
	if len(h.app.Tabs.Peek()) != 1 {
		t.Fatalf("failed save must not close tab")
	}

	// 3) Save choice succeeding writes file, closes tab, and releases watch handle.
	h.app.SaveFunc = nil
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
	tab2.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "discard me "})
	h.app.SyncTabText(tab2)

	h.dialogs.setUnsavedChoice(ChoiceDiscard)
	h.app.RequestCloseTab(tab2.ID)
	h.waitUntil("discard closed", func() bool { return len(h.app.Tabs.Peek()) == 0 })

	got2, _ := os.ReadFile(path)
	if string(got2) != "base edited\n" {
		t.Fatalf("discard should not modify disk, got %q", string(got2))
	}
}

func TestModeToggleAndSidebarCollapse(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "view.md")
	if err := os.WriteFile(path, []byte("# Title\n\nBody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.app.OpenFile(path)
	h.waitUntil("opened", func() bool { return h.app.ActiveTab() != nil })
	tab := h.app.ActiveTab()

	if h.app.ViewMode.Peek() != ModeEdit {
		t.Fatalf("default ViewMode = %v, want ModeEdit", h.app.ViewMode.Peek())
	}

	tab.Buffer.Edit(editor.Edit{Start: 0, End: 7, Text: "# Hello"})
	h.app.SyncTabText(tab)

	h.app.ToggleViewMode()
	if h.app.ViewMode.Peek() != ModePreview {
		t.Fatalf("ViewMode = %v, want ModePreview", h.app.ViewMode.Peek())
	}
	if tab.PreviewText.Peek() != "# Hello\n\nBody\n" {
		t.Fatalf("PreviewText = %q", tab.PreviewText.Peek())
	}
	if h.app.StatusMessage.Peek() == "" {
		t.Fatalf("expected status reminder message on mode toggle")
	}

	h.app.ToggleSidebarOpen()
	if h.app.SidebarOpen.Peek() {
		t.Fatalf("expected SidebarOpen=false")
	}
	h.app.ToggleSidebarOpen()
	if !h.app.SidebarOpen.Peek() {
		t.Fatalf("expected SidebarOpen=true")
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

func TestRecentDirsRecordsFolderAndFileParent(t *testing.T) {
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
	canonA, _ := fileio.CanonicalPath(dirA)
	canonB, _ := fileio.CanonicalPath(dirB)

	store := &memRecentStore{}
	posted := make(chan func(), 64)
	a := New(Config{
		Recent:          store,
		Post:            func(fn func()) { posted <- fn },
		OutlineDebounce: 5 * time.Millisecond,
	})
	t.Cleanup(func() { a.Shutdown() })

	// Opening a file must record its parent directory (dirA), never the file path.
	a.OpenFile(fileA)
	deadline := time.After(2 * time.Second)
	for len(a.Tabs.Peek()) == 0 {
		select {
		case fn := <-posted:
			fn()
		case <-deadline:
			t.Fatal("timeout waiting for OpenFile")
		}
	}
	got := a.RecentDirs.Peek()
	if len(got) != 1 || got[0] != canonA {
		t.Fatalf("RecentDirs after OpenFile = %v, want [%s]", got, canonA)
	}

	// Opening folder B puts B first and keeps A second; reopening A moves A back to front.
	a.OpenFolderPath(dirB)
	got = a.RecentDirs.Peek()
	if len(got) != 2 || got[0] != canonB || got[1] != canonA {
		t.Fatalf("RecentDirs after OpenFolder B = %v, want [%s %s]", got, canonB, canonA)
	}
	a.OpenFolderPath(dirA)
	got = a.RecentDirs.Peek()
	if len(got) != 2 || got[0] != canonA || got[1] != canonB {
		t.Fatalf("RecentDirs after reopen A = %v, want [%s %s]", got, canonA, canonB)
	}

	// Opening more than 5 folders caps RecentDirs at 5, keeping the 5 most recent.
	extra := make([]string, 5)
	for i := range extra {
		d := filepath.Join(root, "Extra"+string(rune('1'+i)))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		canon, _ := fileio.CanonicalPath(d)
		extra[i] = canon
		a.OpenFolderPath(d)
	}
	got = a.RecentDirs.Peek()
	if len(got) != 5 {
		t.Fatalf("RecentDirs len = %d, want 5 (%v)", len(got), got)
	}
	for i := range 5 {
		want := extra[4-i]
		if got[i] != want {
			t.Fatalf("RecentDirs[%d] = %q, want %q", i, got[i], want)
		}
	}

	// Startup load also caps persisted entries at 5.
	preloaded := &memRecentStore{dirs: append([]string{canonA, canonB}, extra...)}
	a2 := New(Config{Recent: preloaded, OutlineDebounce: 5 * time.Millisecond})
	t.Cleanup(func() { a2.Shutdown() })
	if got2 := a2.RecentDirs.Peek(); len(got2) != 5 {
		t.Fatalf("startup RecentDirs len = %d, want 5 (%v)", len(got2), got2)
	}
}
