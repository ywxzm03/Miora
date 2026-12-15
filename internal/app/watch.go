package app

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"mdx/internal/fileio"
	"mdx/internal/l10n"
)

func (a *App) watchTabDir(filePath string) {
	if a.watcher == nil {
		return
	}
	dir := filepath.Dir(filePath)
	if a.dirWatchRef[dir] > 0 {
		a.dirWatchRef[dir]++
		return
	}
	h, err := a.watcher.WatchDir(dir, func(ev WatchEvent) {
		a.post(func() { a.handleDirWatchEvent(ev.DirPath) })
	})
	if err != nil {
		slog.Warn("watch dir failed", "dir", dir, "err", err)
		return
	}
	a.dirWatchRef[dir] = 1
	a.dirWatches[dir] = h
}

func (a *App) unwatchTabDir(filePath string) {
	dir := filepath.Dir(filePath)
	n := a.dirWatchRef[dir]
	if n <= 1 {
		delete(a.dirWatchRef, dir)
		if h, ok := a.dirWatches[dir]; ok {
			_ = h.Close()
			delete(a.dirWatches, dir)
		}
		return
	}
	a.dirWatchRef[dir] = n - 1
}

func (a *App) handleDirWatchEvent(dir string) {
	if a.workspace.FilesOnly() && dir == a.workspace.RootPath() {
		if err := a.workspace.RefreshExpanded(); err == nil {
			a.RebuildFileRows()
		}
	}
	type checkItem struct {
		tab        *Tab
		path       string
		savedBytes []byte
		textVer    uint64
	}
	var targets []checkItem
	for _, tab := range a.Tabs.Peek() {
		if filepath.Dir(tab.Path) != dir || tab.saving {
			continue
		}
		targets = append(targets, checkItem{
			tab:        tab,
			path:       tab.Path,
			savedBytes: tab.saved.bytes,
			textVer:    tab.Editor.Buffer.Version(),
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
						tab := item.tab
						if tab.Path != item.path || a.TabByID(tab.ID) != tab || tab.saving {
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
				tab := item.tab
				if tab.Path != item.path || a.TabByID(tab.ID) != tab || tab.saving {
					return
				}
				if bytes.Equal(res.Content, tab.saved.bytes) {
					return
				}
				if !tab.Dirty.Peek() && tab.Editor.Buffer.Version() == item.textVer {
					a.applyDiskReload(tab, res, l10n.T("文件已从磁盘重载"))
					return
				}
				tab.Conflict.Set(ConflictChanged)
			})
		}
	}()
}
