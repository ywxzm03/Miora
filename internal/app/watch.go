package app

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"mdx/internal/fileio"
)

func (a *App) watchTabDir(filePath string) {
	if a.Watcher == nil {
		return
	}
	dir := filepath.Dir(filePath)
	a.DirWatchRef[dir]++
	if a.DirWatchRef[dir] > 1 {
		return
	}
	h, err := a.Watcher.WatchDir(dir, func(ev WatchEvent) {
		a.post(func() { a.handleDirWatchEvent(ev.DirPath) })
	})
	if err != nil {
		slog.Warn("watch dir failed", "dir", dir, "err", err)
		return
	}
	a.DirWatches[dir] = h
}

func (a *App) unwatchTabDir(filePath string) {
	dir := filepath.Dir(filePath)
	n := a.DirWatchRef[dir]
	if n <= 1 {
		delete(a.DirWatchRef, dir)
		if h, ok := a.DirWatches[dir]; ok {
			_ = h.Close()
			delete(a.DirWatches, dir)
		}
		return
	}
	a.DirWatchRef[dir] = n - 1
}

func (a *App) handleDirWatchEvent(dir string) {
	if a.Workspace.FilesOnly && dir == a.Workspace.RootPath {
		if err := a.Workspace.RefreshExpanded(); err == nil {
			a.rebuildFileRows()
		}
	}
	type checkItem struct {
		tabID      string
		path       string
		savedBytes []byte
		textVer    uint64
	}
	var targets []checkItem
	for _, tab := range a.Tabs.Peek() {
		if filepath.Dir(tab.Path) != dir || tab.Saving {
			continue
		}
		targets = append(targets, checkItem{
			tabID:      tab.ID,
			path:       tab.Path,
			savedBytes: append([]byte(nil), tab.SavedBytes...),
			textVer:    tab.Buffer.Version(),
		})
	}
	if len(targets) == 0 {
		return
	}

	go func() {
		for _, item := range targets {
			res, err := fileio.ReadFile(item.path)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					a.post(func() {
						tab := a.TabByID(item.tabID)
						if tab == nil || tab.Saving {
							return
						}
						tab.Conflict.Set(ConflictDeleted)
						tab.Dirty.Set(true)
					})
				}
				continue
			}
			// Ignore events whose on-disk content matches our own baseline (e.g. our own save).
			if bytes.Equal(res.Content, item.savedBytes) {
				continue
			}
			a.post(func() {
				tab := a.TabByID(item.tabID)
				if tab == nil || tab.Saving {
					return
				}
				if bytes.Equal(res.Content, tab.SavedBytes) {
					return
				}
				if !tab.Dirty.Peek() && tab.Buffer.Version() == item.textVer {
					a.applyDiskReload(tab, res, "文件已从磁盘重载")
					return
				}
				tab.Conflict.Set(ConflictChanged)
			})
		}
	}()
}
