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
)

// OpenFolderPath loads the root directory immediately and starts a bounded background search scan.
func (a *App) OpenFolderPath(dir string) {
	if err := a.workspace.OpenRoot(dir); err != nil {
		slog.Warn("open folder failed", "dir", dir, "err", err)
		if errors.Is(err, os.ErrNotExist) {
			a.removeRecentDir(dir)
		}
		a.NotifyStatus("无法打开文件夹：" + err.Error())
		return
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

// ToggleDir expands or collapses a workspace folder in the file tree.
func (a *App) ToggleDir(dirPath string) {
	if err := a.workspace.ToggleDir(dirPath); err != nil {
		slog.Warn("toggle dir failed", "dir", dirPath, "err", err)
		a.NotifyStatus("读取目录失败：" + err.Error())
		return
	}
	a.RebuildFileRows()
}

// StartRename activates inline renaming for the given file tree path.
func (a *App) StartRename(path string) {
	a.RenamingPath.Set(path)
}

// CancelRename clears inline renaming when it still targets path.
func (a *App) CancelRename(path string) {
	if a.RenamingPath.Peek() == path {
		a.RenamingPath.Set("")
	}
}

// CreateUntitledItem creates an Untitled file or folder in the workspace root.
func (a *App) CreateUntitledItem(directory bool) {
	a.CreateUntitledItemIn(a.workspace.RootPath(), directory)
}

// CreateUntitledItemIn creates an Untitled file or folder in baseDir,
// refreshes the tree, and activates inline renaming on the newly created entry.
func (a *App) CreateUntitledItemIn(baseDir string, directory bool) {
	root := a.workspace.RootPath()
	if root == "" {
		a.NotifyStatus("请先打开文件夹")
		return
	}
	if baseDir == "" {
		baseDir = root
	}
	baseCanon, err := fileio.CanonicalPath(baseDir)
	if err != nil {
		a.NotifyStatus("新建失败：" + err.Error())
		return
	}
	if rel, relErr := filepath.Rel(root, baseCanon); relErr != nil || !filepath.IsLocal(rel) {
		a.NotifyStatus("新建失败：目标目录不在当前工作区")
		return
	}
	go func() {
		path, err := fileio.CreateUntitledItem(baseCanon, directory)
		if err != nil {
			a.post(func() {
				kind := "新建文件"
				if directory {
					kind = "新建文件夹"
				}
				a.NotifyStatus(kind + "失败：" + err.Error())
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
				a.OpenFolderPath(root)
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

// RenameWorkspaceItem renames a file or directory on disk, updates matching open tabs,
// and refreshes the workspace tree.
func (a *App) RenameWorkspaceItem(oldPath, newName string, directory bool) {
	oldCanon, err := fileio.CanonicalPath(oldPath)
	if err != nil {
		a.CancelRename(oldPath)
		a.NotifyStatus("重命名失败：" + err.Error())
		return
	}
	go func() {
		newPath, err := fileio.RenameWorkspaceItem(oldCanon, newName, directory)
		if err != nil {
			a.post(func() {
				a.CancelRename(oldPath)
				a.CancelRename(oldCanon)
				switch {
				case errors.Is(err, fileio.ErrInvalidEntryName):
					a.NotifyStatus("请输入有效的名称")
				case errors.Is(err, fs.ErrExist):
					a.NotifyStatus("当前文件夹已有同名项目")
				default:
					a.NotifyStatus("重命名失败：" + err.Error())
				}
			})
			return
		}
		newCanon, canonErr := fileio.CanonicalPath(newPath)
		if canonErr != nil {
			newCanon = filepath.Clean(newPath)
		}
		a.post(func() {
			a.CancelRename(oldPath)
			a.CancelRename(oldCanon)
			if newCanon != oldCanon {
				a.rememberRenamedPath(oldCanon, newCanon)
				a.reconcileRenamedTabs(oldCanon, newCanon, directory)
				if directory && oldCanon == a.workspace.RootPath() {
					a.removeRecentDir(oldCanon)
					a.OpenFolderPath(newCanon)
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

// DeleteWorkspaceItem deletes a file or directory on disk, closes matching open tabs,
// and refreshes or clears the workspace tree.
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
					a.removeRecentDir(targetCanon)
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

// RebuildFileRows recomputes visible file tree rows for the current SearchQuery.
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

// rememberRenamedPath keeps late async reads attached to a renamed file or directory.
func (a *App) rememberRenamedPath(oldPath, newPath string) {
	for source, target := range a.renamedPaths {
		if target == oldPath {
			a.renamedPaths[source] = newPath
		}
	}
	a.renamedPaths[oldPath] = newPath
}

func (a *App) resolveRenamedPath(path string) string {
	best := ""
	for oldPath := range a.renamedPaths {
		if path == oldPath || strings.HasPrefix(path, oldPath+string(filepath.Separator)) {
			if len(oldPath) > len(best) {
				best = oldPath
			}
		}
	}
	if best == "" {
		return path
	}
	return a.renamedPaths[best] + strings.TrimPrefix(path, best)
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
			if a.SearchQuery.Peek() != "" {
				a.RebuildFileRows()
			}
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
