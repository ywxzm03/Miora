package app

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/fileio"
	"mdx/internal/markdown"
	"mdx/internal/workspace"
)

const defaultOutlineDebounce = 150 * time.Millisecond

// App 表示单窗口 MDX 应用的根状态控制器。
type App struct {
	Tabs             *ui.Signal[[]*Tab]
	ActiveTabID      *ui.Signal[string]
	ViewMode         *ui.Signal[ViewMode]
	ImmersiveMode    *ui.Signal[bool]
	SidebarMode      *ui.Signal[SidebarMode]
	SidebarOpen      *ui.Signal[bool]
	SidebarWidth     *ui.Signal[float32]
	SearchOpen       *ui.Signal[bool]
	SearchQuery      *ui.Signal[string]
	WorkspaceRoot    *ui.Signal[string]
	FileRows         *ui.Signal[[]workspace.FileTreeRow]
	FileTreeFocus    *ui.Signal[string]
	FileTreeSelected *ui.Signal[string]
	RenamingPath     *ui.Signal[string]
	RecentDirs       *ui.Signal[[]string]
	ScanTruncated    *ui.Signal[bool]
	StatusMessage    *ui.Signal[string]
	StatusSeq        *ui.Signal[uint64]

	workspace              *workspace.Index
	workspaceTopLevel      string // 当前工作区会话最初打开的顶级目录
	dialogs                DialogService
	watcher                WatchService
	recent                 RecentStore
	dirWatches             map[string]WatchHandle
	dirWatchRef            map[string]int
	renamedPaths           map[string]string
	saveFunc               func(path string, content []byte) (fileio.FileStamp, error)
	postMu                 sync.RWMutex
	postFn                 PostFunc
	setWindowButtonsHidden func(bool)
	outlineDebounce        time.Duration
	closing                bool
	ctx                    context.Context
	cancel                 context.CancelFunc
}

// New constructs an App controller with initial reactive signals.
func New(cfg Config) *App {
	debounce := cfg.OutlineDebounce
	if debounce <= 0 {
		debounce = defaultOutlineDebounce
	}
	ctx, cancel := context.WithCancel(context.Background())
	var initialRecent []string
	if cfg.Recent != nil {
		if loaded, err := cfg.Recent.Load(); err != nil {
			slog.Warn("load recent dirs failed", "err", err)
		} else {
			initialRecent = normalizeRecentDirs(loaded)
		}
	}
	return &App{
		Tabs:                   ui.NewSignalFunc([]*Tab(nil), nil),
		ActiveTabID:            ui.NewSignal(""),
		ViewMode:               ui.NewSignal(ModeEdit),
		ImmersiveMode:          ui.NewSignal(false),
		SidebarMode:            ui.NewSignal(SidebarFiles),
		SidebarOpen:            ui.NewSignal(true),
		SidebarWidth:           ui.NewSignal[float32](260),
		SearchOpen:             ui.NewSignal(false),
		SearchQuery:            ui.NewSignal(""),
		WorkspaceRoot:          ui.NewSignal(""),
		FileRows:               ui.NewSignalFunc([]workspace.FileTreeRow(nil), nil),
		FileTreeFocus:          ui.NewSignal(""),
		FileTreeSelected:       ui.NewSignal(""),
		RenamingPath:           ui.NewSignal(""),
		RecentDirs:             ui.NewSignalFunc(initialRecent, nil),
		ScanTruncated:          ui.NewSignal(false),
		StatusMessage:          ui.NewSignal(""),
		StatusSeq:              ui.NewSignal[uint64](0),
		workspace:              workspace.NewIndex(),
		dialogs:                cfg.Dialogs,
		watcher:                cfg.Watcher,
		recent:                 cfg.Recent,
		dirWatches:             make(map[string]WatchHandle),
		dirWatchRef:            make(map[string]int),
		renamedPaths:           make(map[string]string),
		postFn:                 cfg.Post,
		setWindowButtonsHidden: cfg.SetWindowButtonsHidden,
		outlineDebounce:        debounce,
		ctx:                    ctx,
		cancel:                 cancel,
	}
}

// SetPost installs the main-thread dispatcher (e.g. Window.Update or Context.Post).
func (a *App) SetPost(fn PostFunc) {
	a.postMu.Lock()
	a.postFn = fn
	a.postMu.Unlock()
}

func (a *App) post(fn func()) {
	if a.ctx.Err() != nil {
		return
	}
	a.postMu.RLock()
	p := a.postFn
	a.postMu.RUnlock()
	if p == nil {
		return
	}
	p(func() {
		if a.ctx.Err() != nil {
			return
		}
		fn()
	})
}

// Shutdown cancels background work, stops timers, and closes active directory watchers.
func (a *App) Shutdown() {
	a.cancel()
	for _, tab := range a.Tabs.Peek() {
		if tab.outlineTimer != nil {
			tab.outlineTimer.Stop()
		}
	}
	for dir, h := range a.dirWatches {
		_ = h.Close()
		delete(a.dirWatches, dir)
	}
	clear(a.dirWatchRef)
}

// ActiveTab returns the currently active tab, or nil when no tab is open.
func (a *App) ActiveTab() *Tab {
	return a.TabByID(a.ActiveTabID.Peek())
}

// TabByID looks up an open tab by its canonical path ID.
func (a *App) TabByID(id string) *Tab {
	if id == "" {
		return nil
	}
	for _, tab := range a.Tabs.Peek() {
		if tab.ID == id {
			return tab
		}
	}
	return nil
}

// NotifyStatus publishes a transient toast message for the UI layer.
func (a *App) NotifyStatus(msg string) {
	a.StatusMessage.Set(msg)
	a.StatusSeq.Update(func(n uint64) uint64 { return n + 1 })
}

// SupportsUnifiedOpen reports whether the active platform dialog can pick both files and folders at once.
func (a *App) SupportsUnifiedOpen() bool {
	_, ok := a.dialogs.(UnifiedOpenDialog)
	return ok
}

// OpenPrimaryDialog opens the unified file/folder picker when supported, or falls back to the file picker.
func (a *App) OpenPrimaryDialog() {
	if a.SupportsUnifiedOpen() {
		a.OpenAnyDialog()
		return
	}
	a.OpenFilesDialog()
}

// OpenAnyDialog prompts with a single unified file/folder picker on platforms that support it.
func (a *App) OpenAnyDialog() {
	u, ok := a.dialogs.(UnifiedOpenDialog)
	if !ok {
		return
	}
	go func() {
		paths, err := u.OpenAny(a.ctx)
		if err != nil {
			slog.Warn("open dialog failed", "err", err)
			a.post(func() { a.NotifyStatus("打开失败：" + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() { a.OpenPaths(paths, true) })
	}()
}

// OpenFilesDialog prompts for one or more Markdown files and opens them.
func (a *App) OpenFilesDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		paths, err := a.dialogs.OpenFiles(a.ctx)
		if err != nil {
			slog.Warn("open files dialog failed", "err", err)
			a.post(func() { a.NotifyStatus("打开文件失败：" + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() {
			for _, p := range paths {
				a.openFile(p, true)
			}
		})
	}()
}

// OpenFolderDialog prompts for a folder and opens it as the workspace root.
func (a *App) OpenFolderDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		dir, err := a.dialogs.OpenFolder(a.ctx)
		if err != nil {
			slog.Warn("open folder dialog failed", "err", err)
			a.post(func() { a.NotifyStatus("打开文件夹失败：" + err.Error()) })
			return
		}
		if dir == "" {
			return
		}
		a.post(func() { a.OpenFolderPath(dir) })
	}()
}

// OpenPaths dispatches mixed file and directory paths to OpenFolderPath / OpenFile.
func (a *App) OpenPaths(paths []string, notifyErr bool) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			if notifyErr {
				a.NotifyStatus("无法打开：" + filepath.Base(p))
			}
			continue
		}
		if info.IsDir() {
			a.OpenFolderPath(p)
		} else {
			a.openFile(p, true)
		}
	}
}

// OpenFile opens a Markdown file or activates its existing tab if already open.
func (a *App) OpenFile(path string) {
	a.openFile(path, false)
}

func (a *App) openFile(path string, focusTree bool) {
	if path == "" {
		return
	}
	path = a.resolveRenamedPath(path)
	if canon, err := fileio.CanonicalPath(path); err == nil {
		if existing := a.TabByID(canon); existing != nil {
			a.SelectTab(existing.ID)
			if focusTree {
				a.focusFileTree(existing.ID)
			}
			return
		}
	}

	go func() {
		res, err := fileio.ReadFile(path)
		if err != nil {
			slog.Warn("read file failed", "path", path, "err", err)
			a.post(func() { a.NotifyStatus("无法打开文件：" + filepath.Base(path) + " (" + err.Error() + ")") })
			return
		}
		a.post(func() {
			a.mountLoadedTab(res)
			if focusTree {
				a.focusFileTree(res.CanonicalPath)
			}
		})
	}()
}

func (a *App) mountLoadedTab(res fileio.ReadResult) {
	res.CanonicalPath = a.resolveRenamedPath(res.CanonicalPath)
	if existing := a.TabByID(res.CanonicalPath); existing != nil {
		a.SelectTab(existing.ID)
		return
	}

	text := string(res.Content)
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageFor(res.CanonicalPath))

	tab := &Tab{
		ID:            res.CanonicalPath,
		Title:         filepath.Base(res.CanonicalPath),
		Path:          res.CanonicalPath,
		Editor:        &editor.State{Buffer: buf},
		PreviewScroll: ui.NewScrollState(),
		PreviewText:   ui.NewSignal(text),
		PreviewEpoch:  ui.NewSignal[uint64](1),
		Dirty:         ui.NewSignal(false),
		Conflict:      ui.NewSignal(ConflictNone),
		Outline:       ui.NewSignalFunc(markdown.OutlineIndex{}, nil),
		ActiveHeading: ui.NewSignal(-1),
		readOnly:      res.ReadOnly,
		savedBytes:    append([]byte(nil), res.Content...),
		diskStamp:     res.Stamp,
		lastTextVer:   buf.Version(),
	}

	tabs := append(append([]*Tab(nil), a.Tabs.Peek()...), tab)
	a.Tabs.Set(tabs)
	a.ActiveTabID.Set(tab.ID)
	a.watchTabDir(tab.Path)
	a.syncFileParentWorkspace(tab.Path)
	a.parseOutlineNow(tab)
}

// SelectTab activates an already open tab and syncs preview text when in preview mode.
func (a *App) SelectTab(id string) {
	tab := a.TabByID(id)
	if tab == nil {
		return
	}
	a.ActiveTabID.Set(tab.ID)
	a.FileTreeSelected.Set(tab.ID)
	a.syncFileParentWorkspace(tab.Path)
	if a.ViewMode.Peek() == ModePreview {
		tab.PreviewText.Set(tab.Editor.Buffer.Snapshot().String())
	}
}

// SelectAdjacentTab selects the tab at offset from the active tab in the tab strip.
func (a *App) SelectAdjacentTab(offset int) {
	tabs := a.Tabs.Peek()
	active := a.ActiveTabID.Peek()
	for i, tab := range tabs {
		if tab.ID == active {
			if next := i + offset; next >= 0 && next < len(tabs) {
				a.SelectTab(tabs[next].ID)
			}
			return
		}
	}
}

// ToggleSidebarMode switches between Files and Outline panels and clears the search input.
func (a *App) ToggleSidebarMode() {
	if a.SidebarMode.Peek() == SidebarFiles {
		a.SidebarMode.Set(SidebarOutline)
	} else {
		a.SidebarMode.Set(SidebarFiles)
	}
	a.SearchQuery.Set("")
	a.SearchOpen.Set(false)
	a.RenamingPath.Set("")
	a.RebuildFileRows()
}

// ToggleSidebarOpen collapses or expands the left sidebar when a file is active and not in immersive mode.
func (a *App) ToggleSidebarOpen() {
	if a.ActiveTabID.Peek() == "" || a.ImmersiveMode.Peek() {
		return
	}
	a.SidebarOpen.Set(!a.SidebarOpen.Peek())
}

// ToggleImmersiveMode toggles distraction-free immersive reading/editing for the active document.
func (a *App) ToggleImmersiveMode() {
	if a.ImmersiveMode.Peek() {
		a.setImmersiveMode(false)
		a.NotifyStatus("已退出沉浸模式")
		return
	}
	if a.ActiveTabID.Peek() == "" {
		return
	}
	a.setImmersiveMode(true)
	a.NotifyStatus("已进入沉浸状态")
}

func (a *App) setImmersiveMode(active bool) {
	if a.ImmersiveMode.Peek() == active {
		return
	}
	a.ImmersiveMode.Set(active)
	if a.setWindowButtonsHidden != nil {
		a.setWindowButtonsHidden(active)
	}
}

// ToggleSearchOpen shows or hides the sidebar search field, clearing the query when closed.
func (a *App) ToggleSearchOpen() {
	next := !a.SearchOpen.Peek()
	a.SearchOpen.Set(next)
	if !next {
		a.SetSearchQuery("")
	}
}

// SetSearchQuery updates the sidebar filter query and recomputes file rows.
func (a *App) SetSearchQuery(q string) {
	a.SearchQuery.Set(q)
	a.RebuildFileRows()
}

// ToggleViewMode switches between Edit and Preview modes and emits a brief status reminder.
func (a *App) ToggleViewMode() {
	tab := a.ActiveTab()
	if tab == nil {
		return
	}
	if a.ViewMode.Peek() == ModeEdit {
		tab.PreviewText.Set(tab.Editor.Buffer.Snapshot().String())
		a.ViewMode.Set(ModePreview)
		a.NotifyStatus("已切换至预览模式")
		return
	}
	items := tab.Outline.Peek().Items
	if ord := tab.ActiveHeading.Peek(); ord >= 0 && ord < len(items) {
		tab.Editor.GoTo(editor.Pos{Line: items[ord].SourceLine - 1})
	}
	a.ViewMode.Set(ModeEdit)
	a.NotifyStatus("已切换至编辑模式")
}

// SelectOutlineHeading selects a heading on the active tab and returns its location.
func (a *App) SelectOutlineHeading(ord int) (*Tab, markdown.HeadingItem, bool) {
	tab := a.ActiveTab()
	if tab == nil {
		return nil, markdown.HeadingItem{}, false
	}
	items := tab.Outline.Peek().Items
	if ord < 0 || ord >= len(items) {
		return nil, markdown.HeadingItem{}, false
	}
	tab.ActiveHeading.Set(ord)
	return tab, items[ord], true
}

// SyncTabText reconciles dirty status, preview text, and debounced outline parsing after buffer changes.
func (a *App) SyncTabText(tab *Tab) {
	if tab == nil {
		return
	}
	buf := tab.Editor.Buffer
	ver := buf.Version()
	if ver == tab.lastTextVer {
		a.syncCursorHeading(tab)
		return
	}
	tab.lastTextVer = ver

	snap := buf.Snapshot()
	curBytes := snapshotBytes(snap)
	dirty := !bytes.Equal(curBytes, tab.savedBytes)
	if !dirty && tab.Conflict.Peek() != ConflictDeleted {
		buf.MarkSaved()
	}
	if tab.Conflict.Peek() == ConflictDeleted {
		dirty = true
	}
	tab.Dirty.Set(dirty)

	if a.ViewMode.Peek() == ModePreview {
		tab.PreviewText.Set(snap.String())
	}
	a.scheduleOutlineParse(tab)
	a.syncCursorHeading(tab)
}

// SetCodeBlockLanguage updates the opening fence language of the code block at 1-based sourceLine,
// marking the tab dirty and syncing preview text immediately. Returns false for unfenced indented blocks.
func (a *App) SetCodeBlockLanguage(tab *Tab, sourceLine int, newLang string) bool {
	if tab == nil {
		return false
	}
	src := tab.Editor.Buffer.Snapshot().String()
	start, end, repl, ok := markdown.ReplaceCodeFenceLanguage(src, sourceLine, newLang)
	if !ok {
		return false
	}
	if src[start:end] == repl {
		return true
	}
	tab.Editor.Buffer.Edit(editor.Edit{Start: start, End: end, Text: repl})
	a.SyncTabText(tab)
	return true
}

func (a *App) syncCursorHeading(tab *Tab) {
	if a.ViewMode.Peek() != ModeEdit {
		return
	}
	line := tab.Editor.CursorPos().Line + 1
	ord := markdown.HeadingAtLine(tab.Outline.Peek().Items, line)
	tab.ActiveHeading.Set(ord)
}

func (a *App) scheduleOutlineParse(tab *Tab) {
	tab.outlineGen++
	gen := tab.outlineGen
	if tab.outlineTimer != nil {
		tab.outlineTimer.Stop()
	}
	tab.outlineTimer = time.AfterFunc(a.outlineDebounce, func() {
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.outlineGen != gen {
				return
			}
			a.parseOutlineNow(tab)
		})
	})
}

func (a *App) parseOutlineNow(tab *Tab) {
	tab.outlineGen++
	gen := tab.outlineGen
	snap := tab.Editor.Buffer.Snapshot()
	ver := snap.Version()
	go func() {
		idx := markdown.ParseOutline(snap.String(), ver)
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.outlineGen != gen {
				return
			}
			tab.Outline.Set(idx)
			a.syncCursorHeading(tab)
		})
	}()
}

func snapshotBytes(snap editor.Snapshot) []byte {
	var buf bytes.Buffer
	_, _ = snap.WriteTo(&buf)
	return buf.Bytes()
}
