package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/settings"
	"github.com/ywxzm03/Miora/internal/workspace"
)

const (
	defaultOutlineDebounce  = 150 * time.Millisecond
	defaultAutoSaveDebounce = 800 * time.Millisecond
	defaultAutoSaveMaxWait  = 8 * time.Second
)

// App 表示单窗口 Miora 应用的根状态控制器。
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
	NoteRows          *ui.Signal[[]workspace.FileTreeRow]
	TempRows          *ui.Signal[[]workspace.FileTreeRow]
	FileRows          *ui.Signal[[]workspace.FileTreeRow]
	HasRoots          *ui.Signal[bool]
	FileTreeFocus     *ui.Signal[string]
	FileTreeSelected  *ui.Signal[string]
	RenamingPath      *ui.Signal[string]
	RenameErrorSeq    *ui.Signal[uint64]
	RecentItems       *ui.Signal[[]RecentItem]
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
	UnsavedPrompt     *ui.Signal[*UnsavedPrompt]
	UpdateState       *ui.Signal[UpdateState]

	appVersion              string
	workspace               *workspace.Index
	initialScansStarted     bool
	autoUpdateStarted       bool
	autoUpdateTimer         *time.Timer
	pendingRelease          *UpdateRelease
	dialogs                 DialogService
	watcher                 WatchService
	fileManager             FileManager
	recent                  RecentStore
	recentSaveDone          chan struct{}
	notesStore              NotesStore
	notesSaveDone           chan struct{}
	settingsStore           settings.Store
	settingsSaveDone        chan struct{}
	exporter                export.Service
	updater                 UpdateService
	onShortcutsChanged      func(settings.Settings, bool)
	onSettingsWindowChanged func(bool)
	onLanguageChanged       func(string)
	onThemeChanged          func(string)
	onRevealWindow          func()
	dirWatches              map[string]WatchHandle
	dirWatchRef             map[string]int
	opening                 map[*pendingOpen]struct{}
	openSem                 chan struct{} // 限制并发大文件读取数，压低多标签同时打开时的瞬时内存峰值
	renames                 []*pendingRename
	fileDraft               *fileDraft
	draftSeq                uint64
	savingPaths             map[*Tab]string
	saveFunc                func(path string, content []byte) (fileio.FileStamp, error)
	postMu                  sync.RWMutex
	postFn                  PostFunc
	setWindowButtonsHidden  func(bool)
	outlineDebounce         time.Duration
	autoSaveDebounce        time.Duration
	autoSaveMaxWait         time.Duration
	closing                 bool
	ioWG                    sync.WaitGroup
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
	autoSaveMaxWait := cfg.AutoSaveMaxWait
	if autoSaveMaxWait <= 0 {
		autoSaveMaxWait = defaultAutoSaveMaxWait
	}
	if autoSaveMaxWait < autoSaveDebounce {
		autoSaveMaxWait = autoSaveDebounce
	}
	ctx, cancel := context.WithCancel(context.Background())
	var initialRecent []RecentItem
	if cfg.Recent != nil {
		if loaded, err := cfg.Recent.Load(); err != nil {
			slog.Warn("load recent items failed", "err", err)
		} else {
			initialRecent = normalizeRecentItems(loaded)
		}
	}
	ws := workspace.NewIndex()
	if cfg.Notes != nil {
		if loaded, err := cfg.Notes.Load(); err != nil {
			slog.Warn("load persisted notes failed", "err", err)
		} else {
			ws.RestoreNotes(loaded)
		}
	}
	initialNotes, initialTemps, initialRows := ws.VisibleSections("", "")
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
	a := &App{
		Tabs:                    ui.NewSignalFunc([]*Tab(nil), nil),
		ActiveTabID:             ui.NewSignal(""),
		ImmersiveMode:           ui.NewSignal(false),
		TypewriterMode:          ui.NewSignal(initialSettings.General.TypewriterMode),
		SidebarMode:             ui.NewSignal(SidebarFiles),
		SidebarOpen:             ui.NewSignal(true),
		SidebarWidth:            ui.NewSignal[float32](260),
		SearchOpen:              ui.NewSignal(false),
		SearchQuery:             ui.NewSignal(""),
		NoteRows:                ui.NewSignalFunc(initialNotes, nil),
		TempRows:                ui.NewSignalFunc(initialTemps, nil),
		FileRows:                ui.NewSignalFunc(initialRows, nil),
		HasRoots:                ui.NewSignal(ws.HasAnyRoots()),
		FileTreeFocus:           ui.NewSignal(""),
		FileTreeSelected:        ui.NewSignal(""),
		RenamingPath:            ui.NewSignal(""),
		RenameErrorSeq:          ui.NewSignal[uint64](0),
		RecentItems:             ui.NewSignalFunc(initialRecent, nil),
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
		UnsavedPrompt:           ui.NewSignal[*UnsavedPrompt](nil),
		UpdateState:             ui.NewSignal(UpdateState{}),
		appVersion:              cfg.AppVersion,
		workspace:               ws,
		dialogs:                 cfg.Dialogs,
		watcher:                 cfg.Watcher,
		fileManager:             cfg.FileManager,
		recent:                  cfg.Recent,
		notesStore:              cfg.Notes,
		settingsStore:           cfg.Settings,
		exporter:                exp,
		updater:                 cfg.Updater,
		onShortcutsChanged:      cfg.OnShortcutsChanged,
		onSettingsWindowChanged: cfg.OnSettingsWindowChanged,
		onLanguageChanged:       cfg.OnLanguageChanged,
		onThemeChanged:          cfg.OnThemeChanged,
		onRevealWindow:          cfg.OnRevealWindow,
		dirWatches:              make(map[string]WatchHandle),
		dirWatchRef:             make(map[string]int),
		opening:                 make(map[*pendingOpen]struct{}),
		openSem:                 make(chan struct{}, 2),
		savingPaths:             make(map[*Tab]string),
		postFn:                  cfg.Post,
		setWindowButtonsHidden:  cfg.SetWindowButtonsHidden,
		outlineDebounce:         debounce,
		autoSaveDebounce:        autoSaveDebounce,
		autoSaveMaxWait:         autoSaveMaxWait,
		ctx:                     ctx,
		cancel:                  cancel,
	}
	if cfg.Post != nil && ws.HasNotes() {
		a.initialScansStarted = true
		a.startAllScans()
	}
	if cfg.Post != nil {
		a.startAutoUpdateCheck()
	}
	return a
}

// SetPost installs the main-thread dispatcher (e.g. Window.Update or Context.Post).
func (a *App) SetPost(fn PostFunc) {
	a.postMu.Lock()
	a.postFn = fn
	a.postMu.Unlock()
	if fn != nil && !a.initialScansStarted && a.workspace.HasNotes() {
		a.initialScansStarted = true
		a.startAllScans()
	}
	if fn != nil {
		a.startAutoUpdateCheck()
	}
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
	a.stopAutoUpdateTimer()
	a.SetPost(nil)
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
	// 等待后台磁盘读写与扫描退出，避免退出后残留未关闭句柄或临时文件
	for _, done := range []chan struct{}{a.settingsSaveDone, a.notesSaveDone, a.recentSaveDone} {
		if done != nil {
			<-done
		}
	}
	a.ioWG.Wait()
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

// FileManagerActionLabel 返回当前系统文件管理器的菜单文案
func (a *App) FileManagerActionLabel() string {
	if a.fileManager != nil {
		return a.fileManager.ActionLabel()
	}
	switch runtime.GOOS {
	case "darwin":
		return l10n.T("打开于访达")
	case "windows":
		return l10n.T("在文件资源管理器中打开")
	default:
		return l10n.T("在文件管理器中打开")
	}
}

// RevealInFileManager 在系统文件管理器中定位或打开指定路径
func (a *App) RevealInFileManager(path string, directory bool) error {
	if a.fileManager == nil {
		return nil
	}
	return a.fileManager.Open(path, directory)
}

func (a *App) notifyStatus(msg string, modeChange bool) {
	a.StatusMessage.Set(msg)
	a.StatusModeChange.Set(modeChange)
	a.StatusSeq.Update(func(n uint64) uint64 { return n + 1 })
}

func (a *App) pickFiles(title string) ([]string, error) {
	if titled, ok := a.dialogs.(TitledOpenDialog); ok {
		return titled.PickFiles(a.ctx, title)
	}
	return a.dialogs.OpenFiles(a.ctx)
}

func (a *App) pickFolder(title string) (string, error) {
	if titled, ok := a.dialogs.(TitledOpenDialog); ok {
		return titled.PickFolder(a.ctx, title)
	}
	return a.dialogs.OpenFolder(a.ctx)
}

func (a *App) OpenFilesDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		paths, err := a.pickFiles(l10n.T("打开 Markdown 文件"))
		if err != nil {
			slog.Warn("open files dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("打开文件失败：%s", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() {
			for _, p := range paths {
				a.openFile(p, true, true)
			}
		})
	}()
}

func (a *App) OpenFolderDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		dir, err := a.pickFolder(l10n.T("打开文件夹"))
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

// ImportFilesDialog 弹出文件选择器并将所选 Markdown 文件原位挂载到常驻笔记区。
func (a *App) ImportFilesDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		paths, err := a.pickFiles(l10n.T("导入 Markdown 文件"))
		if err != nil {
			slog.Warn("import files dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("导入失败：%s", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(func() { a.ImportPaths(paths) })
	}()
}

// ImportFolderDialog 弹出文件夹选择器并将所选文件夹原位挂载到常驻笔记区。
func (a *App) ImportFolderDialog() {
	if a.dialogs == nil {
		return
	}
	go func() {
		dir, err := a.pickFolder(l10n.T("导入文件夹"))
		if err != nil {
			slog.Warn("import folder dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("导入失败：%s", err.Error())) })
			return
		}
		if dir == "" {
			return
		}
		a.post(func() { a.ImportPaths([]string{dir}) })
	}()
}

// OpenPaths 将混合的文件和文件夹路径追加到当前会话（保留现有标签页）。
func (a *App) OpenPaths(paths []string, notifyErr bool) {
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
			a.OpenFolderPath(p)
		} else {
			a.openFile(p, true, true)
		}
	}
}

// OpenRecentItem 打开最近列表中的文件或文件夹；若磁盘项已失效则自动从历史中移除。
func (a *App) OpenRecentItem(path string) {
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			a.RemoveRecentItem(path)
		}
		a.NotifyStatus(l10n.F("无法打开：%s", filepath.Base(path)))
		return
	}
	if info.IsDir() {
		a.OpenFolderPath(path)
		return
	}
	a.openFile(path, true, true)
}

// OpenFile opens a Markdown file or activates its existing tab if already open.
func (a *App) OpenFile(path string) {
	a.openFile(path, false, false)
}

func (a *App) openFile(path string, focusTree, recordRecent bool) {
	if path == "" {
		return
	}
	if canon, err := fileio.CanonicalPath(path); err == nil {
		path = canon
		a.ensureFileMounted(canon, recordRecent)
		if existing := a.TabByID(canon); existing != nil {
			a.SelectTab(existing.ID)
			if focusTree {
				a.focusFileTree(existing.ID)
			}
			return
		}
		for req := range a.opening {
			if req.path == canon {
				req.focusTree = req.focusTree || focusTree
				req.recordRecent = req.recordRecent || recordRecent
				return
			}
		}
	}

	request := &pendingOpen{path: path, focusTree: focusTree, recordRecent: recordRecent}
	a.opening[request] = struct{}{}
	a.readOpenRequest(request)
}

type pendingOpen struct {
	path         string // 主线程持有的当前读取目标
	focusTree    bool
	recordRecent bool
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
	a.ioWG.Add(1)
	go func() {
		defer a.ioWG.Done()
		select {
		case a.openSem <- struct{}{}:
			defer func() { <-a.openSem }()
		case <-a.ctx.Done():
			return
		}
		if a.ctx.Err() != nil {
			return
		}
		res, err := fileio.ReadFile(path)
		var prepared *preparedTab
		if err == nil {
			prepared = prepareLoadedTab(res)
			// 绳索、摘要与大纲均已构建完成，立刻释放原始字节切片避免在 UI 派发队列中常驻数十 MB
			res.Content = nil
		}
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
			a.ensureFileMounted(res.CanonicalPath, request.recordRecent)
			a.mountPreparedTab(res, prepared)
			if request.focusTree {
				a.focusFileTree(res.CanonicalPath)
			}
		})
	}()
}

type preparedTab struct {
	buf     *editor.Buffer
	saved   savedDocument
	outline markdown.OutlineIndex
}

// prepareLoadedTab 在后台线程并行构建绳索缓冲、磁盘摘要与初始大纲，消除大文件打开对 UI 线程的阻塞
func prepareLoadedTab(res fileio.ReadResult) *preparedTab {
	text := unsafe.String(unsafe.SliceData(res.Content), len(res.Content))
	var (
		buf     *editor.Buffer
		outline markdown.OutlineIndex
		saved   savedDocument
	)
	if len(res.Content) >= 32*1024 {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			outline = markdown.ParseOutline(text, 0)
			saved = newSavedDocument(res.Content, 0, res.Stamp)
		}()
		buf = editor.NewBuffer(text)
		buf.SetLanguage(editor.LanguageFor(res.CanonicalPath))
		wg.Wait()
		saved.textLen = buf.Len()
		outline.Version = buf.Version()
	} else {
		buf = editor.NewBuffer(text)
		buf.SetLanguage(editor.LanguageFor(res.CanonicalPath))
		saved = newSavedDocument(res.Content, buf.Len(), res.Stamp)
		outline = markdown.ParseOutline(text, buf.Version())
	}
	return &preparedTab{buf: buf, saved: saved, outline: outline}
}

func (a *App) mountLoadedTab(res fileio.ReadResult) {
	a.mountPreparedTab(res, nil)
}

func (a *App) mountPreparedTab(res fileio.ReadResult, prepared *preparedTab) {
	if existing := a.TabByID(res.CanonicalPath); existing != nil {
		a.SelectTab(existing.ID)
		return
	}

	var (
		buf        *editor.Buffer
		saved      savedDocument
		outline    markdown.OutlineIndex
		hasOutline bool
	)
	if prepared != nil {
		buf = prepared.buf
		saved = prepared.saved
		outline = prepared.outline
		hasOutline = true
	} else {
		// ReadFile 每次返回独立缓冲且后续不修改，直接零拷贝传给 NewBuffer（内部会按块复制进 rope）
		text := unsafe.String(unsafe.SliceData(res.Content), len(res.Content))
		buf = editor.NewBuffer(text)
		buf.SetLanguage(editor.LanguageFor(res.CanonicalPath))
		saved = newSavedDocument(res.Content, buf.Len(), res.Stamp)
	}

	tab := &Tab{
		ID:            res.CanonicalPath,
		Title:         filepath.Base(res.CanonicalPath),
		Path:          res.CanonicalPath,
		Editor:        &editor.State{Buffer: buf},
		Dirty:         ui.NewSignal(false),
		Conflict:      ui.NewSignal(ConflictNone),
		Outline:       ui.NewSignalFunc(outline, nil),
		ActiveHeading: ui.NewSignal(-1),
		readOnly:      res.ReadOnly,
		saved:         saved,
		lastTextVer:   buf.Version(),
	}
	if hasOutline {
		tab.outlineSource = buf.Snapshot()
	}

	tabs := append(append([]*Tab(nil), a.Tabs.Peek()...), tab)
	a.Tabs.Set(tabs)
	a.ActiveTabID.Set(tab.ID)
	a.watchTabDir(tab.Path)
	if hasOutline {
		a.syncCursorHeading(tab)
	} else {
		a.parseOutlineNow(tab)
	}
}

// SelectTab activates an already open tab.
func (a *App) SelectTab(id string) {
	tab := a.TabByID(id)
	if tab == nil {
		return
	}
	a.ActiveTabID.Set(tab.ID)
	a.FileTreeSelected.Set(tab.ID)
	if err := a.workspace.EnsurePathVisible(tab.Path); err == nil {
		a.RebuildFileRows()
	}
}

// MoveTab 将标签从 fromIdx 移动到 toIdx，保持其他标签相对顺序不变
func (a *App) MoveTab(fromIdx, toIdx int) bool {
	tabs := a.Tabs.Peek()
	if fromIdx == toIdx || fromIdx < 0 || fromIdx >= len(tabs) || toIdx < 0 || toIdx >= len(tabs) {
		return false
	}
	next := slices.Clone(tabs)
	moved := next[fromIdx]
	if fromIdx < toIdx {
		copy(next[fromIdx:toIdx], next[fromIdx+1:toIdx+1])
	} else {
		copy(next[toIdx+1:fromIdx+1], next[toIdx:fromIdx])
	}
	next[toIdx] = moved
	a.Tabs.Set(next)
	return true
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

// ToggleTypewriterMode switches typewriter mode; the choice is persisted and only applies in immersive mode.
func (a *App) ToggleTypewriterMode() {
	if a.TypewriterMode.Peek() {
		a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.TypewriterMode = false })
		a.notifyStatus(l10n.T("已关闭打字机模式"), true)
		return
	}
	if a.ActiveTabID.Peek() == "" {
		return
	}
	a.UpdateGeneralConfig(func(cfg *settings.GeneralConfig) { cfg.TypewriterMode = true })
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
	idx := tab.Outline.Peek()
	if ord < 0 || ord >= len(idx.Items) {
		return nil, markdown.HeadingItem{}, false
	}
	heading := idx.Items[ord]
	if buf := tab.Editor.Buffer; idx.Version != buf.Version() {
		pos, ok := buf.ResolvePosition(tab.outlineSource, editor.Pos{Line: heading.SourceLine - 1})
		if !ok {
			a.parseOutlineNow(tab)
			return nil, markdown.HeadingItem{}, false
		}
		heading.SourceLine = pos.Line + 1
	}
	tab.ActiveHeading.Set(ord)
	return tab, heading, true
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
	dirty := buf.Modified() && !tab.saved.matches(snap)
	if !dirty && tab.Conflict.Peek() != ConflictDeleted {
		buf.MarkSaved()
	}
	if tab.Conflict.Peek() == ConflictDeleted {
		dirty = true
	}
	tab.Dirty.Set(dirty)

	if a.Settings.Peek().General.AutoSave && a.canAutoSave(tab) {
		a.scheduleAutoSave(tab)
	} else if !dirty {
		a.cancelAutoSave(tab)
	}

	a.scheduleOutlineParse(tab)
	a.syncCursorHeading(tab)
}

// SetCodeBlockLanguage 修改指定行围栏语言，标记标签为脏并同步预览
// 缩进代码块没有围栏行，返回 false
func (a *App) SetCodeBlockLanguage(tab *Tab, sourceLine int, newLang string) bool {
	if tab == nil || sourceLine < 1 {
		return false
	}
	snap := tab.Editor.Buffer.Snapshot()
	lineIdx := sourceLine - 1
	if lineIdx >= snap.LineCount() {
		return false
	}
	line := snap.Line(lineIdx)
	start, end, repl, ok := markdown.ReplaceCodeFenceLanguage(line, 1, newLang)
	if !ok {
		return false
	}
	if line[start:end] == repl {
		return true
	}
	lineStart := snap.LineStart(lineIdx)
	tab.Editor.Buffer.Edit(editor.Edit{Start: lineStart + start, End: lineStart + end, Text: repl})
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
		idx := markdown.ParseOutlineChunks(snap.Len(), func(fn func(string) bool) {
			snap.Chunks(0, snap.Len(), fn)
		}, ver)
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.outlineGen != gen {
				return
			}
			tab.outlineSource = snap
			tab.Outline.Set(idx)
			a.syncCursorHeading(tab)
		})
	}()
}
