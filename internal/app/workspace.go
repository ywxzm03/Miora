package app

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mdx/internal/fileio"
	"mdx/internal/l10n"
)

// OpenFolderPath loads the root directory immediately and starts a bounded background search scan.
func (a *App) OpenFolderPath(dir string) {
	a.openFolderPath(dir, false)
}

func (a *App) openFolderPath(dir string, keepTabs bool) {
	previousRoot := a.workspace.RootPath()
	previousFilesOnly := a.workspace.FilesOnly()
	if err := a.workspace.OpenRoot(dir); err != nil {
		slog.Warn("open folder failed", "dir", dir, "err", err)
		if errors.Is(err, os.ErrNotExist) {
			a.RemoveRecentDir(dir)
		}
		a.NotifyStatus(l10n.F("无法打开文件夹：%s", err.Error()))
		return
	}
	if !keepTabs && (a.workspace.RootPath() != previousRoot || previousFilesOnly) {
		a.closeTabsExcept(nil)
	}
	a.SidebarMode.Set(SidebarFiles)
	a.SidebarOpen.Set(true)
	a.setImmersiveMode(false)
	a.SearchQuery.Set("")
	a.RenamingPath.Set("")
	a.ScanTruncated.Set(false)
	a.WorkspaceRoot.Set(a.workspace.RootPath())
	a.RebuildFileRows()
	a.focusFileTree("")
	a.recordWorkspaceTopLevel(a.workspace.RootPath())
	a.startBackgroundScan()
}

// RefreshWorkspace reloads expanded directories and refreshes the bounded search index.
func (a *App) RefreshWorkspace() {
	if a.workspace.RootPath() == "" {
		return
	}
	if err := a.workspace.RefreshExpanded(); err != nil {
		slog.Warn("workspace refresh failed", "dir", a.workspace.RootPath(), "err", err)
		return
	}
	a.RebuildFileRows()
	if !a.workspace.FilesOnly() {
		a.startBackgroundScan()
	}
}

func (a *App) ToggleDir(dirPath string) {
	if err := a.workspace.ToggleDir(dirPath); err != nil {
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

// CreateUntitledItemIn 在 baseDir 新建条目，刷新文件树并进入重命名状态。
func (a *App) CreateUntitledItemIn(baseDir string, directory bool) {
	root := a.workspace.RootPath()
	if root == "" {
		a.NotifyStatus(l10n.T("请先打开文件夹"))
		return
	}
	if baseDir == "" {
		baseDir = root
	}
	baseCanon, err := fileio.CanonicalPath(baseDir)
	if err != nil {
		a.NotifyStatus(l10n.F("新建失败：%s", err.Error()))
		return
	}
	if rel, relErr := filepath.Rel(root, baseCanon); relErr != nil || !filepath.IsLocal(rel) {
		a.NotifyStatus(l10n.T("新建失败：目标目录不在当前工作区"))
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
			if root != a.workspace.RootPath() {
				return
			}
			if strings.TrimSpace(a.SearchQuery.Peek()) != "" {
				a.SearchQuery.Set("")
				a.SearchOpen.Set(false)
			}
			if err := a.workspace.EnsureDirExpanded(baseCanon); err != nil {
				slog.Warn("expand create target failed", "dir", baseCanon, "err", err)
			}
			if directory && a.workspace.FilesOnly() {
				a.openFolderPath(root, true)
			} else {
				a.RefreshWorkspace()
			}
			a.RenamingPath.Set(canonPath)
			if readOK {
				a.mountLoadedTab(loaded)
			}
			a.focusFileTree(canonPath)
		})
	}()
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

// RenameWorkspaceItem 重命名磁盘条目，同步已打开标签并刷新文件树。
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
				if directory && oldCanon == a.workspace.RootPath() {
					a.RemoveRecentDir(oldCanon)
					a.openFolderPath(newCanon, true)
				} else {
					if directory {
						a.workspace.RenameExpanded(oldCanon, newCanon)
					}
					a.RefreshWorkspace()
					a.focusFileTree(newCanon)
				}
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

// DeleteWorkspaceItem 删除磁盘条目，关闭对应标签并刷新或清空工作区。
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
				if directory && targetCanon == a.workspace.RootPath() {
					a.RemoveRecentDir(targetCanon)
					a.clearWorkspace()
				} else {
					a.RefreshWorkspace()
				}
			}
			done(err)
		})
	}()
}

func (a *App) clearWorkspace() {
	a.workspace.Clear()
	a.workspaceTopLevel = ""
	a.WorkspaceRoot.Set("")
	a.SearchQuery.Set("")
	a.SearchOpen.Set(false)
	a.RenamingPath.Set("")
	a.ScanTruncated.Set(false)
	a.FileRows.Set(nil)
	a.FileTreeFocus.Set("")
	a.FileTreeSelected.Set("")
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
	a.FileRows.Set(a.workspace.VisibleRows(a.SearchQuery.Peek()))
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
				a.FileTreeFocus.Set(path)
				return
			}
		}
	}
	a.FileTreeSelected.Set(rows[0].Path)
	a.FileTreeFocus.Set(rows[0].Path)
}

func (a *App) startBackgroundScan() {
	gen, rootPath, opts := a.workspace.NextScan()
	go func() {
		res, err := fileio.ScanBounded(rootPath, opts)
		if err != nil {
			slog.Warn("workspace scan failed", "dir", rootPath, "err", err)
			return
		}
		a.post(func() {
			if !a.workspace.ApplyScan(gen, res) {
				return
			}
			a.ScanTruncated.Set(res.Truncated)
			if res.Truncated {
				slog.Info("workspace scan reached cap", "dir", rootPath, "max", opts.MaxEntries)
			}
			a.RebuildFileRows()
		})
	}()
}

func (a *App) syncFileParentWorkspace(filePath string) {
	if a.workspace.RootPath() != "" && !a.workspace.FilesOnly() {
		return
	}
	parentDir := filepath.Dir(filePath)
	if parentDir == a.workspace.RootPath() {
		return
	}
	if err := a.workspace.OpenFileParent(parentDir); err != nil {
		slog.Warn("open file parent dir failed", "dir", parentDir, "err", err)
		a.RebuildFileRows()
		return
	}
	a.ScanTruncated.Set(false)
	a.WorkspaceRoot.Set(a.workspace.RootPath())
	a.RebuildFileRows()
	a.recordWorkspaceTopLevel(a.workspace.RootPath())
}
