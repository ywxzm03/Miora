package app

import (
	"log/slog"
	"os"

	"github.com/ywxzm03/Miora/internal/fileio"
)

const maxRecentItems = 10

func (a *App) recordRecentPath(canon string, isDir bool) {
	if canon == "" {
		return
	}
	prev := a.RecentItems.Peek()
	next := make([]RecentItem, 0, min(len(prev)+1, maxRecentItems))
	next = append(next, RecentItem{Path: canon, IsDir: isDir})
	for _, item := range prev {
		if item.Path == canon {
			continue
		}
		next = append(next, item)
		if len(next) >= maxRecentItems {
			break
		}
	}
	a.RecentItems.Set(next)
	a.persistRecentItems(next)
}

// RemoveRecentItem removes a folder or file from the recent list.
func (a *App) RemoveRecentItem(path string) {
	prev := a.RecentItems.Peek()
	next := make([]RecentItem, 0, len(prev))
	changed := false
	for _, item := range prev {
		if item.Path == path {
			changed = true
			continue
		}
		next = append(next, item)
	}
	if !changed {
		return
	}
	a.RecentItems.Set(next)
	a.persistRecentItems(next)
}

func (a *App) remapRecentItem(oldPath, newPath string, isDir bool) {
	prev := a.RecentItems.Peek()
	next := make([]RecentItem, 0, len(prev))
	changed := false
	for _, item := range prev {
		if updated, ok := remapPath(item.Path, oldPath, newPath, isDir); ok {
			item.Path = updated
			changed = true
		}
		next = append(next, item)
	}
	if !changed {
		return
	}
	a.RecentItems.Set(next)
	a.persistRecentItems(next)
}

func (a *App) persistRecentItems(items []RecentItem) {
	if a.recent == nil {
		return
	}
	paths := make([]string, len(items))
	for i, item := range items {
		paths[i] = item.Path
	}
	previous := a.recentSaveDone
	done := make(chan struct{})
	a.recentSaveDone = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		if a.ctx.Err() != nil {
			return
		}
		if err := a.recent.Save(paths); err != nil {
			slog.Warn("save recent items failed", "err", err)
		}
	}()
}

func normalizeRecentItems(paths []string) []RecentItem {
	seen := make(map[string]struct{}, len(paths))
	out := make([]RecentItem, 0, min(len(paths), maxRecentItems))
	for _, p := range paths {
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		canon, err := fileio.CanonicalPath(p)
		if err != nil {
			continue
		}
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		out = append(out, RecentItem{Path: canon, IsDir: info.IsDir()})
		if len(out) >= maxRecentItems {
			break
		}
	}
	return out
}
