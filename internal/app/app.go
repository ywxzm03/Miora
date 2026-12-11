package app

import (
	"bytes"
	"context"
	"errors"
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

const (
	defaultOutlineDebounce = 150 * time.Millisecond
	maxRecentDirs          = 5
)

// App 表示单窗口 MDX 应用的根状态控制器。
type App struct {
	Tabs          *ui.Signal[[]*Tab]
	ActiveTabID   *ui.Signal[string]
	ViewMode      *ui.Signal[ViewMode]
	ImmersiveMode *ui.Signal[bool]
	SidebarMode   *ui.Signal[SidebarMode]
	SidebarOpen   *ui.Signal[bool]
	SidebarWidth  *ui.Signal[float32]
	SearchOpen    *ui.Signal[bool]
	SearchQuery   *ui.Signal[string]
	WorkspaceRoot *ui.Signal[string]
	FileRows      *ui.Signal[[]workspace.FileTreeRow]
	RecentDirs    *ui.Signal[[]string]
	ScanTruncated *ui.Signal[bool]
	StatusMessage *ui.Signal[string]
	StatusSeq     *ui.Signal[uint64]

	Workspace   *workspace.Index
	Dialogs     DialogService
	Watcher     WatchService
	Recent      RecentStore
	DirWatches  map[string]WatchHandle
	DirWatchRef map[string]int
	SaveFunc    func(path string, snap editor.Snapshot, stamp fileio.FileStamp) (fileio.FileStamp, error)

	postMu          sync.RWMutex
	postFn          PostFunc
	outlineDebounce time.Duration
	closing         bool
	ctx             context.Context
	cancel          context.CancelFunc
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
		Tabs:            ui.NewSignalFunc([]*Tab(nil), nil),
		ActiveTabID:     ui.NewSignal(""),
		ViewMode:        ui.NewSignal(ModeEdit),
		ImmersiveMode:   ui.NewSignal(false),
		SidebarMode:     ui.NewSignal(SidebarFiles),
		SidebarOpen:     ui.NewSignal(true),
		SidebarWidth:    ui.NewSignal[float32](260),
		SearchOpen:      ui.NewSignal(false),
		SearchQuery:     ui.NewSignal(""),
		WorkspaceRoot:   ui.NewSignal(""),
		FileRows:        ui.NewSignalFunc([]workspace.FileTreeRow(nil), nil),
		RecentDirs:      ui.NewSignalFunc(initialRecent, nil),
		ScanTruncated:   ui.NewSignal(false),
		StatusMessage:   ui.NewSignal(""),
		StatusSeq:       ui.NewSignal[uint64](0),
		Workspace:       workspace.NewIndex(),
		Dialogs:         cfg.Dialogs,
		Watcher:         cfg.Watcher,
		Recent:          cfg.Recent,
		DirWatches:      make(map[string]WatchHandle),
		DirWatchRef:     make(map[string]int),
		postFn:          cfg.Post,
		outlineDebounce: debounce,
		ctx:             ctx,
		cancel:          cancel,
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
	for dir, h := range a.DirWatches {
		_ = h.Close()
		delete(a.DirWatches, dir)
	}
	clear(a.DirWatchRef)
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
	_, ok := a.Dialogs.(UnifiedOpenDialog)
	return ok
}

// OpenAnyDialog prompts with a single unified file/folder picker on platforms that support it.
func (a *App) OpenAnyDialog() {
	u, ok := a.Dialogs.(UnifiedOpenDialog)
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
		a.post(func() {
			for _, p := range paths {
				info, statErr := os.Stat(p)
				if statErr != nil {
					a.NotifyStatus("无法打开：" + filepath.Base(p))
					continue
				}
				if info.IsDir() {
					a.OpenFolderPath(p)
				} else {
					a.OpenFile(p)
				}
			}
		})
	}()
}

// OpenFilesDialog prompts for one or more Markdown files and opens them.
func (a *App) OpenFilesDialog() {
	if a.Dialogs == nil {
		return
	}
	go func() {
		paths, err := a.Dialogs.OpenFiles(a.ctx)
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
				a.OpenFile(p)
			}
		})
	}()
}

// OpenFolderDialog prompts for a folder and opens it as the workspace root.
func (a *App) OpenFolderDialog() {
	if a.Dialogs == nil {
		return
	}
	go func() {
		dir, err := a.Dialogs.OpenFolder(a.ctx)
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

// OpenFolderPath loads the root directory immediately and starts a bounded background search scan.
func (a *App) OpenFolderPath(dir string) {
	if err := a.Workspace.OpenRoot(dir); err != nil {
		slog.Warn("open folder failed", "dir", dir, "err", err)
		if errors.Is(err, os.ErrNotExist) {
			a.removeRecentDir(dir)
		}
		a.NotifyStatus("无法打开文件夹：" + err.Error())
		return
	}
	a.SidebarMode.Set(SidebarFiles)
	a.SidebarOpen.Set(true)
	a.ImmersiveMode.Set(false)
	a.SearchQuery.Set("")
	a.ScanTruncated.Set(false)
	a.WorkspaceRoot.Set(a.Workspace.RootPath)
	a.rebuildFileRows()
	a.recordRecentDir(a.Workspace.RootPath)

	gen := a.Workspace.ScanGen
	rootPath := a.Workspace.RootPath
	opts := a.Workspace.Options
	go func() {
		res, err := fileio.ScanBounded(rootPath, opts)
		if err != nil {
			slog.Warn("workspace scan failed", "dir", rootPath, "err", err)
			return
		}
		a.post(func() {
			if !a.Workspace.ApplyScan(gen, res) {
				return
			}
			a.ScanTruncated.Set(res.Truncated)
			if res.Truncated {
				slog.Info("workspace scan reached cap", "dir", rootPath, "max", opts.MaxEntries)
			}
			if a.SearchQuery.Peek() != "" {
				a.rebuildFileRows()
			}
		})
	}()
}

// RefreshWorkspace reloads expanded directories and refreshes the bounded search index.
func (a *App) RefreshWorkspace() {
	if a.Workspace.RootPath == "" {
		return
	}
	if err := a.Workspace.RefreshExpanded(); err != nil {
		slog.Warn("workspace refresh failed", "dir", a.Workspace.RootPath, "err", err)
		return
	}
	a.rebuildFileRows()
	if a.Workspace.FilesOnly {
		return
	}

	a.Workspace.ScanGen++
	gen := a.Workspace.ScanGen
	rootPath := a.Workspace.RootPath
	opts := a.Workspace.Options
	go func() {
		res, err := fileio.ScanBounded(rootPath, opts)
		if err != nil {
			return
		}
		a.post(func() {
			if !a.Workspace.ApplyScan(gen, res) {
				return
			}
			a.ScanTruncated.Set(res.Truncated)
			if a.SearchQuery.Peek() != "" {
				a.rebuildFileRows()
			}
		})
	}()
}

// OpenFile opens a Markdown file or activates its existing tab if already open.
func (a *App) OpenFile(path string) {
	if path == "" {
		return
	}
	if canon, err := fileio.CanonicalPath(path); err == nil {
		if existing := a.TabByID(canon); existing != nil {
			a.SelectTab(existing.ID)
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
		a.post(func() { a.mountLoadedTab(res) })
	}()
}

func (a *App) mountLoadedTab(res fileio.ReadResult) {
	if existing := a.TabByID(res.CanonicalPath); existing != nil {
		a.SelectTab(existing.ID)
		return
	}

	text := string(res.Content)
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageFor(res.CanonicalPath))
	ed := &editor.State{
		Buffer:         buf,
		SoftWrap:       true,
		LineNumbers:    editor.LineNumbersOff,
		NoFolding:      true,
		NoIndentGuides: true,
		NoActiveLine:   true,
	}

	saved := append([]byte(nil), res.Content...)
	tab := &Tab{
		ID:            res.CanonicalPath,
		Title:         filepath.Base(res.CanonicalPath),
		Path:          res.CanonicalPath,
		Buffer:        buf,
		Editor:        ed,
		PreviewScroll: ui.NewScrollState(),
		PreviewText:   ui.NewSignal(text),
		PreviewEpoch:  ui.NewSignal[uint64](1),
		Dirty:         ui.NewSignal(false),
		Conflict:      ui.NewSignal(ConflictNone),
		Outline:       ui.NewSignalFunc(markdown.OutlineIndex{}, nil),
		ActiveHeading: ui.NewSignal(-1),
		ReadOnly:      res.ReadOnly,
		SavedBytes:    saved,
		DiskStamp:     res.Stamp,
		LastTextVer:   buf.Version(),
	}

	tabs := append(append([]*Tab(nil), a.Tabs.Peek()...), tab)
	a.Tabs.Set(tabs)
	a.ActiveTabID.Set(tab.ID)
	a.watchTabDir(tab.Path)
	a.syncFileParentWorkspace(tab.Path)
	a.recordRecentDir(filepath.Dir(tab.Path))
	a.parseOutlineNow(tab)
}

func (a *App) recordRecentDir(dir string) {
	if dir == "" {
		return
	}
	canon, err := fileio.CanonicalPath(dir)
	if err != nil {
		canon = filepath.Clean(dir)
	}
	prev := a.RecentDirs.Peek()
	next := make([]string, 0, min(len(prev)+1, maxRecentDirs))
	next = append(next, canon)
	for _, p := range prev {
		if p == canon {
			continue
		}
		next = append(next, p)
		if len(next) >= maxRecentDirs {
			break
		}
	}
	a.RecentDirs.Set(next)
	a.persistRecentDirs(next)
}

func (a *App) removeRecentDir(dir string) {
	prev := a.RecentDirs.Peek()
	next := make([]string, 0, len(prev))
	changed := false
	for _, p := range prev {
		if p == dir {
			changed = true
			continue
		}
		next = append(next, p)
	}
	if !changed {
		return
	}
	a.RecentDirs.Set(next)
	a.persistRecentDirs(next)
}

func (a *App) persistRecentDirs(dirs []string) {
	if a.Recent == nil {
		return
	}
	toSave := append([]string(nil), dirs...)
	go func() {
		if err := a.Recent.Save(toSave); err != nil {
			slog.Warn("save recent dirs failed", "err", err)
		}
	}()
}

func normalizeRecentDirs(dirs []string) []string {
	seen := make(map[string]struct{}, len(dirs))
	out := make([]string, 0, min(len(dirs), maxRecentDirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		info, err := os.Stat(d)
		if err != nil || !info.IsDir() {
			continue
		}
		canon, err := fileio.CanonicalPath(d)
		if err != nil {
			continue
		}
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		out = append(out, canon)
		if len(out) >= maxRecentDirs {
			break
		}
	}
	return out
}

func (a *App) syncFileParentWorkspace(filePath string) {
	if a.Workspace.RootPath != "" && !a.Workspace.FilesOnly {
		return
	}
	parentDir := filepath.Dir(filePath)
	if parentDir == a.Workspace.RootPath {
		return
	}
	if err := a.Workspace.OpenFileParent(parentDir); err != nil {
		slog.Warn("open file parent dir failed", "dir", parentDir, "err", err)
		a.rebuildFileRows()
		return
	}
	a.ScanTruncated.Set(false)
	a.WorkspaceRoot.Set(a.Workspace.RootPath)
	a.rebuildFileRows()
}

// SelectTab activates an already open tab and syncs preview text when in preview mode.
func (a *App) SelectTab(id string) {
	tab := a.TabByID(id)
	if tab == nil {
		return
	}
	a.ActiveTabID.Set(tab.ID)
	a.syncFileParentWorkspace(tab.Path)
	if a.ViewMode.Peek() == ModePreview {
		tab.PreviewText.Set(tab.Buffer.Snapshot().String())
	}
}

// ToggleDir expands or collapses a workspace folder in the file tree.
func (a *App) ToggleDir(dirPath string) {
	if err := a.Workspace.ToggleDir(dirPath); err != nil {
		slog.Warn("toggle dir failed", "dir", dirPath, "err", err)
		a.NotifyStatus("读取目录失败：" + err.Error())
		return
	}
	a.rebuildFileRows()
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
	a.rebuildFileRows()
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
		a.ImmersiveMode.Set(false)
		a.NotifyStatus("已退出沉浸模式")
		return
	}
	if a.ActiveTabID.Peek() == "" {
		return
	}
	a.ImmersiveMode.Set(true)
	if ui.Cmd == ui.Super {
		a.NotifyStatus("已进入沉浸模式（⌘⇧Enter 退出）")
	} else {
		a.NotifyStatus("已进入沉浸模式（Ctrl+Shift+Enter 退出）")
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
	a.rebuildFileRows()
}

// ToggleViewMode switches between Edit and Preview modes and emits a brief status reminder.
func (a *App) ToggleViewMode() {
	if a.ActiveTab() == nil {
		return
	}
	if a.ViewMode.Peek() == ModeEdit {
		tab := a.ActiveTab()
		tab.PreviewText.Set(tab.Buffer.Snapshot().String())
		a.ViewMode.Set(ModePreview)
		a.NotifyStatus("已切换至预览模式")
		return
	}
	a.ViewMode.Set(ModeEdit)
	a.NotifyStatus("已切换至编辑模式")
}

// SyncTabText reconciles dirty status, preview text, and debounced outline parsing after buffer changes.
func (a *App) SyncTabText(tab *Tab) {
	if tab == nil {
		return
	}
	ver := tab.Buffer.Version()
	if ver == tab.LastTextVer {
		a.SyncCursorHeading(tab)
		return
	}
	tab.LastTextVer = ver

	snap := tab.Buffer.Snapshot()
	curBytes := snapshotBytes(snap)
	dirty := !bytes.Equal(curBytes, tab.SavedBytes)
	if !dirty && tab.Conflict.Peek() != ConflictDeleted {
		tab.Buffer.MarkSaved()
	}
	if tab.Conflict.Peek() == ConflictDeleted {
		dirty = true
	}
	tab.Dirty.Set(dirty)

	if a.ViewMode.Peek() == ModePreview {
		tab.PreviewText.Set(snap.String())
	}
	a.scheduleOutlineParse(tab)
	a.SyncCursorHeading(tab)
}

// SyncCursorHeading updates ActiveHeading from the current editor cursor line (1-based).
func (a *App) SyncCursorHeading(tab *Tab) {
	if tab == nil || a.ViewMode.Peek() != ModeEdit {
		return
	}
	line := tab.Editor.CursorPos().Line + 1
	ord := markdown.HeadingAtLine(tab.Outline.Peek().Items, line)
	tab.ActiveHeading.Set(ord)
}

func (a *App) scheduleOutlineParse(tab *Tab) {
	tab.OutlineGen++
	gen := tab.OutlineGen
	if tab.outlineTimer != nil {
		tab.outlineTimer.Stop()
	}
	tab.outlineTimer = time.AfterFunc(a.outlineDebounce, func() {
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.OutlineGen != gen {
				return
			}
			a.parseOutlineNow(tab)
		})
	})
}

func (a *App) parseOutlineNow(tab *Tab) {
	tab.OutlineGen++
	gen := tab.OutlineGen
	snap := tab.Buffer.Snapshot()
	ver := snap.Version()
	go func() {
		idx := markdown.ParseOutline(snap.String(), ver)
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.OutlineGen != gen {
				return
			}
			tab.Outline.Set(idx)
			if a.ViewMode.Peek() == ModeEdit {
				a.SyncCursorHeading(tab)
			}
		})
	}()
}

func (a *App) rebuildFileRows() {
	var openEntries []fileio.DirEntry
	if a.Workspace.RootPath == "" {
		tabs := a.Tabs.Peek()
		openEntries = make([]fileio.DirEntry, 0, len(tabs))
		for _, tab := range tabs {
			openEntries = append(openEntries, fileio.DirEntry{
				Path: tab.Path,
				Name: tab.Title,
			})
		}
	}
	a.FileRows.Set(a.Workspace.VisibleRows(a.SearchQuery.Peek(), openEntries))
}

func snapshotBytes(snap editor.Snapshot) []byte {
	var buf bytes.Buffer
	_, _ = snap.WriteTo(&buf)
	return buf.Bytes()
}
