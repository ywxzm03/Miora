package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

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
	a.ImmersiveMode.Set(false)
	a.SearchQuery.Set("")
	a.ScanTruncated.Set(false)
	a.WorkspaceRoot.Set(a.workspace.RootPath())
	a.RebuildFileRows()
	a.recordRecentDir(a.workspace.RootPath())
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

// CreateWorkspaceItem creates an entry in the current directory and refreshes the matching workspace.
func (a *App) CreateWorkspaceItem(name string, directory bool, done func(error)) {
	root := a.workspace.RootPath()
	if root == "" {
		done(errors.New("请先打开文件夹"))
		return
	}
	go func() {
		path, err := fileio.CreateWorkspaceItem(root, name, directory)
		a.post(func() {
			if err == nil && root == a.workspace.RootPath() {
				if directory && a.workspace.FilesOnly() {
					a.OpenFolderPath(root)
				} else {
					a.RefreshWorkspace()
				}
				if !directory {
					a.OpenFile(path)
				}
			}
			done(err)
		})
	}()
}

// RebuildFileRows recomputes visible file tree rows for the current SearchQuery.
func (a *App) RebuildFileRows() {
	a.FileRows.Set(a.workspace.VisibleRows(a.SearchQuery.Peek()))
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
}
