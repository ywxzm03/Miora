package app

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/workspace"
)

// OpenFolderPath 将文件夹追加挂载到临时区（已在常驻笔记区则直接定位展开），不关闭现有标签。
func (a *App) OpenFolderPath(dir string) {
	canon, inNotes, added, err := a.workspace.AddTemp(dir)
	if err != nil {
		slog.Warn("open folder failed", "dir", dir, "err", err)
		if errors.Is(err, os.ErrNotExist) {
			a.RemoveRecentItem(dir)
		}
		a.NotifyStatus(l10n.F("无法打开文件夹：%s", err.Error()))
		return
	}
	if inNotes || !added {
		if err := a.workspace.EnsureDirExpanded(canon); err != nil {
			slog.Warn("expand folder failed", "dir", canon, "err", err)
		}
	}
	a.SidebarMode.Set(SidebarFiles)
	a.SidebarOpen.Set(true)
	a.setImmersiveMode(false)
	a.SearchQuery.Set("")
	a.SearchOpen.Set(false)
	a.RenamingPath.Set("")
	a.RebuildFileRows()
	a.focusFileTree(canon)
	a.recordRecentPath(canon, true)
	if added {
		a.startScans(a.workspace.NextScanFor(canon))
	}
}

// ImportPaths 将文件或文件夹原位挂载到常驻笔记区，自动合并子项并从临时区迁出。
func (a *App) ImportPaths(paths []string) {
	var (
		lastPath   string
		anyChanged bool
		scanRoots  []string
	)
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			slog.Warn("import path failed", "path", p, "err", err)
			a.NotifyStatus(l10n.F("导入失败：%s", filepath.Base(p)))
			continue
		}
		canon, changed, err := a.workspace.AddNote(p, true)
		if err != nil {
			slog.Warn("import path failed", "path", p, "err", err)
			a.NotifyStatus(l10n.F("导入失败：%s", err.Error()))
			continue
		}
		lastPath = canon
		if changed {
			anyChanged = true
		}
		if info.IsDir() {
			if err := a.workspace.EnsureDirExpanded(canon); err != nil {
				slog.Warn("expand imported dir failed", "dir", canon, "err", err)
			}
			scanRoots = append(scanRoots, canon)
		} else {
			_ = a.workspace.EnsurePathVisible(canon)
		}
	}
	if lastPath == "" {
		return
	}
	if anyChanged {
		a.persistNotes()
	}
	a.SidebarMode.Set(SidebarFiles)
	a.SidebarOpen.Set(true)
	a.setImmersiveMode(false)
	a.SearchQuery.Set("")
	a.SearchOpen.Set(false)
	a.RenamingPath.Set("")
	a.RebuildFileRows()
	a.focusFileTree(lastPath)
	for _, root := range scanRoots {
		a.startScans(a.workspace.NextScanFor(root))
	}
}

// ImportPath 将单个文件或文件夹原位挂载到常驻笔记区。
func (a *App) ImportPath(path string) {
	a.ImportPaths([]string{path})
}

// RemoveNoteRoot 将顶层挂载项从常驻笔记区移除，不删除磁盘文件，不关闭已打开标签。
func (a *App) RemoveNoteRoot(path string) {
	if !a.workspace.RemoveNote(path) {
		return
	}
	a.persistNotes()
	a.RebuildFileRows()
}

// RemoveTempRoot 将顶层挂载项从临时打开区移除，不删除磁盘文件，不关闭已打开标签。
func (a *App) RemoveTempRoot(path string) {
	if !a.workspace.RemoveTemp(path) {
		return
	}
	a.RebuildFileRows()
}

// ClearTempRoots 清空临时打开区的全部条目。
func (a *App) ClearTempRoots() {
	if !a.workspace.ClearTemp() {
		return
	}
	a.RebuildFileRows()
}

// RootForPath 返回包含 targetPath 的顶层挂载信息。
func (a *App) RootForPath(targetPath string) (rootPath string, rootIsDir bool, section workspace.Section, ok bool) {
	return a.workspace.RootFor(targetPath)
}

// IsNotePath 报告 targetPath 是否已被常驻笔记区覆盖。
func (a *App) IsNotePath(targetPath string) bool {
	return a.workspace.IsNotePath(targetPath)
}

// ensureFileMounted 确保打开的外部单文件挂载在临时区（若尚未被笔记区或临时区覆盖）。
func (a *App) ensureFileMounted(canon string, recordRecent bool) {
	_, _, _, alreadyMounted := a.workspace.RootFor(canon)
	if !alreadyMounted {
		_, _, _, err := a.workspace.AddTemp(canon)
		if err != nil {
			return
		}
		if recordRecent {
			a.recordRecentPath(canon, false)
		}
	} else if recordRecent {
		a.recordRecentPath(canon, false)
	}
	_ = a.workspace.EnsurePathVisible(canon)
	a.RebuildFileRows()
}

// RefreshWorkspace 刷新所有已展开目录并更新后台搜索索引。
func (a *App) RefreshWorkspace() {
	if !a.workspace.HasAnyRoots() {
		return
	}
	a.workspace.RefreshExpanded()
	a.RebuildFileRows()
	a.startAllScans()
}

func (a *App) ToggleDir(section workspace.Section, dirPath string) {
	if err := a.workspace.ToggleDir(section, dirPath); err != nil {
		slog.Warn("toggle dir failed", "dir", dirPath, "err", err)
		a.NotifyStatus(l10n.F("读取目录失败：%s", err.Error()))
		return
	}
	a.RebuildFileRows()
}

func (a *App) StartRename(path string) {
	a.RenamingPath.Set(path)
}

func (a *App) CancelRename(path string) {
	if a.RenamingPath.Peek() == path {
		a.RenamingPath.Set("")
	}
}

// CreateUntitledItemIn 在已挂载目录 baseDir 内新建文件或文件夹并进入重命名状态。
func (a *App) CreateUntitledItemIn(baseDir string, directory bool) {
	if baseDir == "" {
		a.CreateItemWithDialog(directory)
		return
	}
	baseCanon, err := fileio.CanonicalPath(baseDir)
	if err != nil {
		a.NotifyStatus(l10n.F("新建失败：%s", err.Error()))
		return
	}
	if !a.workspace.ContainsDir(baseCanon) {
		a.CreateItemWithDialog(directory)
		return
	}
	go func() {
		path, err := fileio.CreateUntitledItem(baseCanon, directory)
		if err != nil {
			a.post(func() {
				kind := l10n.T("新建文件")
				if directory {
					kind = l10n.T("新建文件夹")
				}
				a.NotifyStatus(l10n.F("%s失败：%s", kind, err.Error()))
			})
			return
		}
		var (
			canonPath string
			loaded    fileio.ReadResult
			readOK    bool
		)
		if !directory {
			if res, readErr := fileio.ReadFile(path); readErr == nil {
				loaded = res
				canonPath = res.CanonicalPath
				readOK = true
			}
		}
		if canonPath == "" {
			if canon, canonErr := fileio.CanonicalPath(path); canonErr == nil {
				canonPath = canon
			} else {
				canonPath = filepath.Clean(path)
			}
		}
		a.post(func() {
			if !a.workspace.ContainsDir(baseCanon) {
				return
			}
			if strings.TrimSpace(a.SearchQuery.Peek()) != "" {
				a.SearchQuery.Set("")
				a.SearchOpen.Set(false)
			}
			if err := a.workspace.EnsureDirExpanded(baseCanon); err != nil {
				slog.Warn("expand create target failed", "dir", baseCanon, "err", err)
			}
			a.RefreshWorkspace()
			a.RenamingPath.Set(canonPath)
			if readOK {
				a.mountLoadedTab(loaded)
			}
			a.focusFileTree(canonPath)
		})
	}()
}

// CreateItemWithDialog 弹出系统路径选择器新建文件或文件夹，并按「新建项常驻」设置自动挂载。
func (a *App) CreateItemWithDialog(directory bool) {
	if a.dialogs == nil {
		return
	}
	if directory {
		a.createFolderWithDialog()
		return
	}
	a.createFileWithDialog()
}

func (a *App) createFolderWithDialog() {
	go func() {
		parentDir, err := a.pickFolder(l10n.T("选择新建文件夹位置"))
		if err != nil {
			slog.Warn("choose new folder location failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("新建失败：%s", err.Error())) })
			return
		}
		if strings.TrimSpace(parentDir) == "" {
			return
		}
		created, err := fileio.CreateUntitledItem(parentDir, true)
		if err != nil {
			a.post(func() { a.NotifyStatus(l10n.F("%s失败：%s", l10n.T("新建文件夹"), err.Error())) })
			return
		}
		canonPath := filepath.Clean(created)
		if c, cErr := fileio.CanonicalPath(created); cErr == nil {
			canonPath = c
		}
		a.post(func() {
			a.mountCreatedTopLevel(canonPath, nil, true)
		})
	}()
}

func (a *App) createFileWithDialog() {
	saver, ok := a.dialogs.(SaveFileDialog)
	if !ok {
		a.NotifyStatus(l10n.T("当前平台暂不支持保存对话框"))
		return
	}
	go func() {
		outPath, err := saver.SaveFile(a.ctx, SaveDialogOptions{
			Title:       l10n.T("新建文件"),
			DefaultPath: "Untitled.md",
			FilterName:  "Markdown",
			Extension:   "md",
		})
		if err != nil {
			slog.Warn("create file dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("新建失败：%s", err.Error())) })
			return
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return
		}
		if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".md" && ext != ".markdown" {
			outPath += ".md"
		}
		if err := os.WriteFile(outPath, nil, 0o644); err != nil {
			a.post(func() { a.NotifyStatus(l10n.F("%s失败：%s", l10n.T("新建文件"), err.Error())) })
			return
		}
		loaded, err := fileio.ReadFile(outPath)
		if err != nil {
			a.post(func() { a.NotifyStatus(l10n.F("%s失败：%s", l10n.T("新建文件"), err.Error())) })
			return
		}
		a.post(func() {
			a.mountCreatedTopLevel(loaded.CanonicalPath, &loaded, false)
		})
	}()
}

func (a *App) mountCreatedTopLevel(canonPath string, loaded *fileio.ReadResult, startRename bool) {
	if strings.TrimSpace(a.SearchQuery.Peek()) != "" {
		a.SearchQuery.Set("")
		a.SearchOpen.Set(false)
	}
	persist := a.Settings.Peek().General.PersistNewItems
	if persist {
		if _, changed, err := a.workspace.AddNote(canonPath, true); err == nil && changed {
			a.persistNotes()
		}
	} else {
		_, _, _, _ = a.workspace.AddTemp(canonPath)
	}
	_ = a.workspace.EnsurePathVisible(canonPath)
	a.SidebarMode.Set(SidebarFiles)
	a.SidebarOpen.Set(true)
	a.setImmersiveMode(false)
	a.RefreshWorkspace()
	if loaded != nil {
		a.mountLoadedTab(*loaded)
	}
	a.focusFileTree(canonPath)
	if startRename {
		a.RenamingPath.Set(canonPath)
	}
}

type pendingRename struct {
	path      string
	directory bool
	after     []func() // 重命名完成后在主线程恢复重叠路径上的操作
}

func (a *App) renameAffecting(path string) *pendingRename {
	for _, rename := range a.renames {
		if _, match := remapPath(path, rename.path, rename.path, rename.directory); match {
			return rename
		}
	}
	return nil
}

// RenameWorkspaceItem 重命名磁盘条目，同步已打开标签、常驻挂载与文件树。
func (a *App) RenameWorkspaceItem(oldPath, newName string, directory bool) {
	oldCanon, err := fileio.CanonicalPath(oldPath)
	if err != nil {
		a.CancelRename(oldPath)
		a.NotifyStatus(l10n.F("重命名失败：%s", err.Error()))
		return
	}
	resume := func() { a.RenameWorkspaceItem(oldPath, newName, directory) }
	for _, rename := range a.renames {
		_, nested := remapPath(oldCanon, rename.path, rename.path, rename.directory)
		_, contains := remapPath(rename.path, oldCanon, oldCanon, directory)
		if nested || contains {
			rename.after = append(rename.after, resume)
			return
		}
	}
	for tab, path := range a.savingPaths {
		if _, match := remapPath(path, oldCanon, oldCanon, directory); match {
			tab.afterSave = append(tab.afterSave, func(bool) { resume() })
			return
		}
	}
	rename := &pendingRename{path: oldCanon, directory: directory}
	a.renames = append(a.renames, rename)
	go func() {
		newPath, err := fileio.RenameWorkspaceItem(oldCanon, newName, directory)
		newCanon := newPath
		if err == nil {
			if canonical, canonErr := fileio.CanonicalPath(newPath); canonErr == nil {
				newCanon = canonical
			}
		}
		a.post(func() {
			defer a.finishRename(rename)
			a.CancelRename(oldPath)
			a.CancelRename(oldCanon)
			if err != nil {
				switch {
				case errors.Is(err, fileio.ErrInvalidEntryName):
					a.NotifyStatus(l10n.T("请输入有效的名称"))
				case errors.Is(err, fs.ErrExist):
					a.NotifyStatus(l10n.T("当前文件夹已有同名项目"))
				default:
					a.NotifyStatus(l10n.F("重命名失败：%s", err.Error()))
				}
				return
			}
			if newCanon != oldCanon {
				for request := range a.opening {
					if path, ok := remapPath(request.path, oldCanon, newCanon, directory); ok {
						request.path = path
					}
				}
				a.reconcileRenamedTabs(oldCanon, newCanon, directory)
				a.remapRecentItem(oldCanon, newCanon, directory)
				if a.workspace.RenamePath(oldCanon, newCanon, directory) {
					a.persistNotes()
				}
				a.RefreshWorkspace()
				a.focusFileTree(newCanon)
			}
		})
	}()
}

func (a *App) finishRename(rename *pendingRename) {
	a.renames = slices.DeleteFunc(a.renames, func(r *pendingRename) bool { return r == rename })
	for _, resume := range rename.after {
		resume()
	}
}

// DeleteWorkspaceItem 删除磁盘条目，关闭对应标签并同步文件树与挂载记录。
func (a *App) DeleteWorkspaceItem(targetPath string, directory bool, done func(error)) {
	targetCanon, err := fileio.CanonicalPath(targetPath)
	if err != nil {
		done(err)
		return
	}
	go func() {
		err := fileio.DeleteWorkspaceItem(targetCanon, directory)
		a.post(func() {
			if err == nil {
				a.closeTabsUnder(targetCanon, directory)
				a.RemoveRecentItem(targetCanon)
				if a.workspace.HandleDeletedPath(targetCanon, directory) {
					a.persistNotes()
				}
				a.RefreshWorkspace()
				if !a.workspace.HasAnyRoots() {
					a.SearchQuery.Set("")
					a.SearchOpen.Set(false)
					a.RenamingPath.Set("")
					a.FileTreeFocus.Set("")
					a.FileTreeSelected.Set("")
					a.RebuildFileRows()
				} else if a.FileTreeSelected.Peek() == targetCanon {
					a.focusFileTree(filepath.Dir(targetCanon))
				}
			}
			done(err)
		})
	}()
}

func (a *App) reconcileRenamedTabs(oldPath, newPath string, directory bool) {
	tabs := a.Tabs.Peek()
	activeID := a.ActiveTabID.Peek()
	changed := false
	nextActive := activeID

	for _, tab := range tabs {
		updated, matched := remapPath(tab.Path, oldPath, newPath, directory)
		if !matched {
			continue
		}
		a.unwatchTabDir(tab.Path)
		if tab.ID == activeID {
			nextActive = updated
		}
		tab.ID = updated
		tab.Path = updated
		tab.Title = filepath.Base(updated)
		if tab.Conflict.Peek() == ConflictDeleted {
			tab.Conflict.Set(ConflictNone)
		}
		a.watchTabDir(tab.Path)
		changed = true
	}
	if !changed {
		return
	}
	a.Tabs.Set(slices.Clone(tabs))
	if nextActive != activeID {
		a.ActiveTabID.Set(nextActive)
	}
}

func (a *App) closeTabsUnder(targetPath string, directory bool) {
	var toClose []string
	for _, tab := range a.Tabs.Peek() {
		if _, matched := remapPath(tab.Path, targetPath, targetPath, directory); matched {
			toClose = append(toClose, tab.ID)
		}
	}
	for _, id := range toClose {
		a.removeTab(id)
	}
}

func remapPath(p, oldPath, newPath string, directory bool) (string, bool) {
	if p == oldPath {
		return newPath, true
	}
	if !directory {
		return p, false
	}
	prefix := oldPath + string(filepath.Separator)
	if strings.HasPrefix(p, prefix) {
		return newPath + p[len(oldPath):], true
	}
	return p, false
}

func (a *App) RebuildFileRows() {
	notes, temps, all := a.workspace.VisibleSections(a.SearchQuery.Peek())
	a.NoteRows.Set(notes)
	a.TempRows.Set(temps)
	a.FileRows.Set(all)
	a.HasRoots.Set(a.workspace.HasAnyRoots())
	a.ScanTruncated.Set(a.workspace.ScanTruncated())
}

// focusFileTree keeps keyboard focus in the file tree after opening or changing a workspace item.
func (a *App) focusFileTree(path string) {
	rows := a.FileRows.Peek()
	if len(rows) == 0 {
		a.FileTreeFocus.Set("")
		a.FileTreeSelected.Set("")
		return
	}
	if path != "" {
		for _, row := range rows {
			if row.Path == path {
				a.FileTreeSelected.Set(path)
				a.FileTreeFocus.Set(row.Key())
				return
			}
		}
	}
	a.FileTreeSelected.Set(rows[0].Path)
	a.FileTreeFocus.Set(rows[0].Key())
}

func (a *App) startAllScans() {
	a.startScans(a.workspace.NextAllScans())
}

func (a *App) startScans(tasks []workspace.ScanTask) {
	for _, task := range tasks {
		t := task
		go func() {
			res, err := fileio.ScanBounded(t.RootPath, t.Options)
			if err != nil {
				slog.Warn("workspace scan failed", "dir", t.RootPath, "err", err)
				return
			}
			a.post(func() {
				if !a.workspace.ApplyScan(t.RootPath, t.Gen, res) {
					return
				}
				if res.Truncated {
					slog.Info("workspace scan reached cap", "dir", t.RootPath, "max", t.Options.MaxEntries)
				}
				a.RebuildFileRows()
			})
		}()
	}
}

func (a *App) persistNotes() {
	if a.notesStore == nil {
		return
	}
	entries := a.workspace.NoteEntries()
	previous := a.notesSaveDone
	done := make(chan struct{})
	a.notesSaveDone = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		if err := a.notesStore.Save(entries); err != nil {
			slog.Warn("save persisted notes failed", "err", err)
		}
	}()
}
