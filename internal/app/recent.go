package app

import (
	"log/slog"
	"os"
	"path/filepath"

	"mdx/internal/fileio"
)

const maxRecentDirs = 5

// recordWorkspaceTopLevel records the original top-level directory and treats descendant folders as navigation.
func (a *App) recordWorkspaceTopLevel(dir string) {
	if dir == "" {
		return
	}
	if a.workspaceTopLevel != "" && isNestedWorkspacePath(a.workspaceTopLevel, dir) {
		return
	}
	a.workspaceTopLevel = dir
	a.recordRecentDir(dir)
}

func isNestedWorkspacePath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

func (a *App) recordRecentDir(canon string) {
	prev := a.RecentDirs.Peek()
	next := make([]string, 0, min(len(prev)+1, maxRecentDirs))
	next = append(next, canon)
	for _, p := range prev {
		if p == canon {
			continue
		}
		next = append(next, p)
		if len(next) >= maxRecentDirs {
			break
		}
	}
	a.RecentDirs.Set(next)
	a.persistRecentDirs(next)
}

// RemoveRecentDir removes a folder from the recent list.
func (a *App) RemoveRecentDir(dir string) {
	prev := a.RecentDirs.Peek()
	next := make([]string, 0, len(prev))
	changed := false
	for _, p := range prev {
		if p == dir {
			changed = true
			continue
		}
		next = append(next, p)
	}
	if !changed {
		return
	}
	a.RecentDirs.Set(next)
	a.persistRecentDirs(next)
}

func (a *App) persistRecentDirs(dirs []string) {
	if a.recent == nil {
		return
	}
	toSave := append([]string(nil), dirs...)
	previous := a.recentSaveDone
	done := make(chan struct{})
	a.recentSaveDone = done
	go func() {
		defer close(done)
		// Keep earlier snapshots from overwriting a newer list.
		if previous != nil {
			<-previous
		}
		if err := a.recent.Save(toSave); err != nil {
			slog.Warn("save recent dirs failed", "err", err)
		}
	}()
}

func normalizeRecentDirs(dirs []string) []string {
	seen := make(map[string]struct{}, len(dirs))
	out := make([]string, 0, min(len(dirs), maxRecentDirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		info, err := os.Stat(d)
		if err != nil || !info.IsDir() {
			continue
		}
		canon, err := fileio.CanonicalPath(d)
		if err != nil {
			continue
		}
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		out = append(out, canon)
		if len(out) >= maxRecentDirs {
			break
		}
	}
	return out
}
