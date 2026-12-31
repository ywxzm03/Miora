package app

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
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
	if a.workspace.ContainsDir(dir) {
		a.workspace.RefreshExpanded()
		a.RebuildFileRows()
	}
	type checkItem struct {
		tab     *Tab
		path    string
		saved   savedDocument
		textVer uint64
	}
	var targets []checkItem
	for _, tab := range a.Tabs.Peek() {
		if filepath.Dir(tab.Path) != dir || tab.saving {
			continue
		}
		targets = append(targets, checkItem{
			tab:     tab,
			path:    tab.Path,
			saved:   tab.saved,
			textVer: tab.Editor.Buffer.Version(),
		})
	}
	if len(targets) == 0 {
		return
	}

	a.ioWG.Add(1)
	go func() {
		defer a.ioWG.Done()
		for _, item := range targets {
			if a.ctx.Err() != nil {
				return
			}
			// 先以轻量 Stat 过滤自身保存与未变动的同目录标签，避免大文档重复整篇读盘
			if stamp, serr := fileio.StatFile(item.path); serr == nil {
				if stamp.Same(item.saved.stamp) {
					continue
				}
			} else if errors.Is(serr, os.ErrNotExist) {
				a.post(func() {
					tab := item.tab
					if tab.Path != item.path || a.TabByID(tab.ID) != tab || tab.saving {
						return
					}
					a.cancelAutoSave(tab)
					tab.Conflict.Set(ConflictDeleted)
					tab.Dirty.Set(true)
				})
				continue
			}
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
			if item.saved.matchesBytes(res.Content) {
				continue
			}
			a.post(func() {
				tab := item.tab
				if tab.Path != item.path || a.TabByID(tab.ID) != tab || tab.saving {
					return
				}
				if tab.saved.matchesBytes(res.Content) {
					return
				}
				if !tab.Dirty.Peek() && tab.Editor.Buffer.Version() == item.textVer {
					a.applyDiskReload(tab, res, l10n.T("文件已从磁盘重载"))
					return
				}
				a.cancelAutoSave(tab)
				tab.Conflict.Set(ConflictChanged)
			})
		}
	}()
}
