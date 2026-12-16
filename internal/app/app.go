package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"mdx/internal/export"
	"mdx/internal/fileio"
	"mdx/internal/l10n"
	"mdx/internal/markdown"
	"mdx/internal/settings"
	"mdx/internal/workspace"
)

const (
	defaultOutlineDebounce  = 150 * time.Millisecond
	defaultAutoSaveDebounce = 800 * time.Millisecond
)

// App 表示单窗口 MDX 应用的根状态控制器。
type App struct {
	Tabs              *ui.Signal[[]*Tab]
	ActiveTabID       *ui.Signal[string]
	ImmersiveMode     *ui.Signal[bool]
	TypewriterMode    *ui.Signal[bool]
	SidebarMode       *ui.Signal[SidebarMode]
	SidebarOpen       *ui.Signal[bool]
	SidebarWidth      *ui.Signal[float32]
	SearchOpen        *ui.Signal[bool]
	SearchQuery       *ui.Signal[string]
	WorkspaceRoot     *ui.Signal[string]
	FileRows          *ui.Signal[[]workspace.FileTreeRow]
	FileTreeFocus     *ui.Signal[string]
	FileTreeSelected  *ui.Signal[string]
	RenamingPath      *ui.Signal[string]
	RecentDirs        *ui.Signal[[]string]
	ScanTruncated     *ui.Signal[bool]
	StatusMessage     *ui.Signal[string]
	StatusModeChange  *ui.Signal[bool]
	StatusSeq         *ui.Signal[uint64]
	SettingsOpen      *ui.Signal[bool]
	SettingsSection   *ui.Signal[settings.Section]
	Settings          *ui.Signal[settings.Settings]
	Lang              *ui.Signal[l10n.Lang]
	Exporting         *ui.Signal[bool]
	RecordingShortcut *ui.Signal[bool]

	workspace               *workspace.Index
	workspaceTopLevel       string // 当前工作区会话最初打开的顶级目录
	dialogs                 DialogService
	watcher                 WatchService
	recent                  RecentStore
	recentSaveDone          chan struct{}
	settingsStore           settings.Store
	settingsSaveDone        chan struct{}
	exporter                export.Service
	onShortcutsChanged      func(settings.Settings, bool)
	onSettingsWindowChanged func(bool)
	onLanguageChanged       func(string)
	onThemeChanged          func(string)
	dirWatches              map[string]WatchHandle
	dirWatchRef             map[string]int
	opening                 map[*pendingOpen]struct{}
	renames                 []*pendingRename
	savingPaths             map[*Tab]string
	saveFunc                func(path string, content []byte) (fileio.FileStamp, error)
	postMu                  sync.RWMutex
	postFn                  PostFunc
	setWindowButtonsHidden  func(bool)
	outlineDebounce         time.Duration
	autoSaveDebounce        time.Duration
	closing                 bool
	ctx                     context.Context
	cancel                  context.CancelFunc
}

func New(cfg Config) *App {
	debounce := cfg.OutlineDebounce
	if debounce <= 0 {
		debounce = defaultOutlineDebounce
	}
	autoSaveDebounce := cfg.AutoSaveDebounce
	if autoSaveDebounce <= 0 {
		autoSaveDebounce = defaultAutoSaveDebounce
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
	initialSettings := settings.Default()
	if cfg.Settings != nil {
		if loaded, err := cfg.Settings.Load(); err != nil {
			slog.Warn("load settings failed", "err", err)
		} else {
			initialSettings = loaded.Normalized()
		}
	}
	exp := cfg.Exporter
	if exp == nil {
		exp = export.New(nil)
	}
	initialLang := l10n.ApplyPreference(initialSettings.General.Language)
	return &App{
		Tabs:                    ui.NewSignalFunc([]*Tab(nil), nil),
		ActiveTabID:             ui.NewSignal(""),
		ImmersiveMode:           ui.NewSignal(false),
		TypewriterMode:          ui.NewSignal(false),
		SidebarMode:             ui.NewSignal(SidebarFiles),
		SidebarOpen:             ui.NewSignal(true),
		SidebarWidth:            ui.NewSignal[float32](260),
		SearchOpen:              ui.NewSignal(false),
		SearchQuery:             ui.NewSignal(""),
		WorkspaceRoot:           ui.NewSignal(""),
		FileRows:                ui.NewSignalFunc([]workspace.FileTreeRow(nil), nil),
		FileTreeFocus:           ui.NewSignal(""),
		FileTreeSelected:        ui.NewSignal(""),
		RenamingPath:            ui.NewSignal(""),
		RecentDirs:              ui.NewSignalFunc(initialRecent, nil),
		ScanTruncated:           ui.NewSignal(false),
		StatusMessage:           ui.NewSignal(""),
		StatusModeChange:        ui.NewSignal(false),
		StatusSeq:               ui.NewSignal[uint64](0),
		SettingsOpen:            ui.NewSignal(false),
		SettingsSection:         ui.NewSignal(settings.SectionGeneral),
		Settings:                ui.NewSignalFunc(initialSettings, nil),
		Lang:                    ui.NewSignal(initialLang),
		Exporting:               ui.NewSignal(false),
		RecordingShortcut:       ui.NewSignal(false),
		workspace:               workspace.NewIndex(),
		dialogs:                 cfg.Dialogs,
		watcher:                 cfg.Watcher,
		recent:                  cfg.Recent,
		settingsStore:           cfg.Settings,
		exporter:                exp,
		onShortcutsChanged:      cfg.OnShortcutsChanged,
		onSettingsWindowChanged: cfg.OnSettingsWindowChanged,
		onLanguageChanged:       cfg.OnLanguageChanged,
		onThemeChanged:          cfg.OnThemeChanged,
		dirWatches:              make(map[string]WatchHandle),
		dirWatchRef:             make(map[string]int),
		opening:                 make(map[*pendingOpen]struct{}),
		savingPaths:             make(map[*Tab]string),
		postFn:                  cfg.Post,
		setWindowButtonsHidden:  cfg.SetWindowButtonsHidden,
		outlineDebounce:         debounce,
		autoSaveDebounce:        autoSaveDebounce,
		ctx:                     ctx,
		cancel:                  cancel,
	}
}

// SetPost installs the main-thread dispatcher (e.g. Window.Update or Context.Post).
func (a *App) SetPost(fn PostFunc) {
	a.postMu.Lock()
	a.postFn = fn
	a.postMu.Unlock()
}

// EnsurePost installs fn as the dispatcher only when no dispatcher is set yet.
func (a *App) EnsurePost(fn PostFunc) {
	a.postMu.Lock()
	if a.postFn == nil {
		a.postFn = fn
	}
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
		a.cancelAutoSave(tab)
	}
	for dir, h := range a.dirWatches {
		_ = h.Close()
		delete(a.dirWatches, dir)
	}
	clear(a.dirWatchRef)
}

func (a *App) ActiveTab() *Tab {
	return a.TabByID(a.ActiveTabID.Peek())
}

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

func (a *App) NotifyStatus(msg string) {
	a.notifyStatus(msg, false)
}

func (a *App) notifyStatus(msg string, modeChange bool) {
	a.StatusMessage.Set(msg)
	a.StatusModeChange.Set(modeChange)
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
			a.post(func() { a.NotifyStatus(l10n.F("打开失败：%s", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() { a.OpenPaths(paths, true) })
	}()
}

func (a *App) OpenFilesDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		paths, err := a.dialogs.OpenFiles(a.ctx)
		if err != nil {
			slog.Warn("open files dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("打开文件失败：%s", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() {
			a.closeTabsExcept(paths)
			for _, p := range paths {
				a.openFile(p, true)
			}
		})
	}()
}

func (a *App) OpenFolderDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		dir, err := a.dialogs.OpenFolder(a.ctx)
		if err != nil {
			slog.Warn("open folder dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("打开文件夹失败：%s", err.Error())) })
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
	var dirs, files []string
	for _, p := range paths {
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			if notifyErr {
				a.NotifyStatus(l10n.F("无法打开：%s", filepath.Base(p)))
			}
			continue
		}
		if info.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	for _, dir := range dirs {
		a.OpenFolderPath(dir)
	}
	if len(files) == 0 {
		return
	}
	a.closeTabsExcept(files)
	for _, file := range files {
		a.openFile(file, true)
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
	if canon, err := fileio.CanonicalPath(path); err == nil {
		path = canon
		if existing := a.TabByID(canon); existing != nil {
			a.SelectTab(existing.ID)
			if focusTree {
				a.focusFileTree(existing.ID)
			}
			return
		}
	}

	request := &pendingOpen{path: path, focusTree: focusTree}
	a.opening[request] = struct{}{}
	a.readOpenRequest(request)
}

func (a *App) closeTabsExcept(paths []string) {
	keep := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		canon, err := fileio.CanonicalPath(path)
		if err != nil {
			canon = filepath.Clean(path)
		}
		keep[canon] = struct{}{}
	}
	for request := range a.opening {
		if _, ok := keep[request.path]; !ok {
			delete(a.opening, request)
		}
	}
	tabs := a.Tabs.Peek()
	next := make([]*Tab, 0, len(tabs))
	activeKept := false
	for _, tab := range tabs {
		if _, ok := keep[tab.ID]; ok {
			next = append(next, tab)
			if tab.ID == a.ActiveTabID.Peek() {
				activeKept = true
			}
			continue
		}
		if tab.outlineTimer != nil {
			tab.outlineTimer.Stop()
			tab.outlineTimer = nil
		}
		a.cancelAutoSave(tab)
		a.unwatchTabDir(tab.Path)
	}
	if len(next) == len(tabs) {
		return
	}
	a.Tabs.Set(next)
	if activeKept {
		return
	}
	if len(next) == 0 {
		a.ActiveTabID.Set("")
		a.SidebarOpen.Set(true)
		a.setImmersiveMode(false)
		return
	}
	a.SelectTab(next[0].ID)
}

type pendingOpen struct {
	path      string // 主线程持有的当前读取目标
	focusTree bool
}

func (a *App) readOpenRequest(request *pendingOpen) {
	if _, ok := a.opening[request]; !ok {
		return
	}
	path := request.path
	if rename := a.renameAffecting(path); rename != nil {
		rename.after = append(rename.after, func() { a.readOpenRequest(request) })
		return
	}
	go func() {
		res, err := fileio.ReadFile(path)
		a.post(func() {
			if _, ok := a.opening[request]; !ok {
				return
			}
			if path != request.path || a.renameAffecting(path) != nil {
				a.readOpenRequest(request)
				return
			}
			delete(a.opening, request)
			if err != nil {
				slog.Warn("read file failed", "path", path, "err", err)
				a.NotifyStatus(l10n.F("无法打开文件：%s (%s)", filepath.Base(path), err.Error()))
				return
			}
			a.mountLoadedTab(res)
			if request.focusTree {
				a.focusFileTree(res.CanonicalPath)
			}
		})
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

	tab := &Tab{
		ID:            res.CanonicalPath,
		Title:         filepath.Base(res.CanonicalPath),
		Path:          res.CanonicalPath,
		Editor:        &editor.State{Buffer: buf},
		Dirty:         ui.NewSignal(false),
		Conflict:      ui.NewSignal(ConflictNone),
		Outline:       ui.NewSignalFunc(markdown.OutlineIndex{}, nil),
		ActiveHeading: ui.NewSignal(-1),
		readOnly:      res.ReadOnly,
		saved:         savedDocument{bytes: res.Content, textLen: buf.Len(), stamp: res.Stamp},
		lastTextVer:   buf.Version(),
	}

	tabs := append(append([]*Tab(nil), a.Tabs.Peek()...), tab)
	a.Tabs.Set(tabs)
	a.ActiveTabID.Set(tab.ID)
	a.watchTabDir(tab.Path)
	a.syncFileParentWorkspace(tab.Path)
	a.parseOutlineNow(tab)
}

// SelectTab activates an already open tab.
func (a *App) SelectTab(id string) {
	tab := a.TabByID(id)
	if tab == nil {
		return
	}
	a.ActiveTabID.Set(tab.ID)
	a.FileTreeSelected.Set(tab.ID)
	a.syncFileParentWorkspace(tab.Path)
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

func (a *App) ToggleImmersiveMode() {
	if a.ImmersiveMode.Peek() {
		a.setImmersiveMode(false)
		a.notifyStatus(l10n.T("已退出沉浸模式"), true)
		return
	}
	if a.ActiveTabID.Peek() == "" {
		return
	}
	a.setImmersiveMode(true)
	a.notifyStatus(l10n.T("已进入沉浸状态"), true)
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

// ToggleTypewriterMode switches typewriter mode; the choice is remembered and only applies in immersive mode.
func (a *App) ToggleTypewriterMode() {
	if a.TypewriterMode.Peek() {
		a.TypewriterMode.Set(false)
		a.notifyStatus(l10n.T("已关闭打字机模式"), true)
		return
	}
	if a.ActiveTabID.Peek() == "" {
		return
	}
	a.TypewriterMode.Set(true)
	a.notifyStatus(l10n.T("已开启打字机模式"), true)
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
	dirty := !tab.saved.matches(snap)
	if !dirty && tab.Conflict.Peek() != ConflictDeleted {
		buf.MarkSaved()
	}
	if tab.Conflict.Peek() == ConflictDeleted {
		dirty = true
	}
	tab.Dirty.Set(dirty)

	if dirty && !tab.readOnly && tab.Conflict.Peek() == ConflictNone && a.Settings.Peek().General.AutoSave {
		a.scheduleAutoSave(tab)
	} else if !dirty {
		a.cancelAutoSave(tab)
	}

	a.scheduleOutlineParse(tab)
	a.syncCursorHeading(tab)
}

// SetCodeBlockLanguage 修改指定行围栏语言，标记标签为脏并同步预览。
// 缩进代码块没有围栏行，返回 false。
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
