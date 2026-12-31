package app

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/markdown"
)

func (a *App) SaveActiveTab() {
	if tab := a.ActiveTab(); tab != nil {
		a.SaveTab(tab)
	}
}

// SaveTab serializes disk writes for tab and verifies the disk stamp before overwriting.
func (a *App) SaveTab(tab *Tab) {
	if tab == nil {
		return
	}
	a.saveTab(tab, false, false, nil)
}

// ForceSaveTab overwrites disk even when an external modification conflict was detected.
func (a *App) ForceSaveTab(tab *Tab) {
	if tab == nil {
		return
	}
	a.saveTab(tab, true, false, nil)
}

func (a *App) scheduleAutoSave(tab *Tab) {
	if tab == nil {
		return
	}
	tab.autoSaveGen++
	gen := tab.autoSaveGen
	if tab.autoSaveTimer != nil {
		tab.autoSaveTimer.Stop()
	}
	tab.autoSaveTimer = time.AfterFunc(a.autoSaveDebounce, func() {
		a.post(func() {
			if a.TabByID(tab.ID) != tab || tab.autoSaveGen != gen {
				return
			}
			if !a.Settings.Peek().General.AutoSave || !tab.Dirty.Peek() || tab.readOnly || tab.Conflict.Peek() != ConflictNone {
				return
			}
			a.saveTab(tab, false, true, nil)
		})
	})
}

func (a *App) cancelAutoSave(tab *Tab) {
	if tab == nil {
		return
	}
	tab.autoSaveGen++
	if tab.autoSaveTimer != nil {
		tab.autoSaveTimer.Stop()
		tab.autoSaveTimer = nil
	}
}

func (a *App) saveTab(tab *Tab, force, silent bool, onDone func(ok bool)) {
	a.cancelAutoSave(tab)
	if tab.readOnly {
		if !silent {
			a.NotifyStatus(l10n.T("文件为只读，无法原地保存"))
		}
		if onDone != nil {
			onDone(false)
		}
		return
	}
	if rename := a.renameAffecting(tab.Path); rename != nil {
		rename.after = append(rename.after, func() {
			if a.TabByID(tab.ID) == tab {
				a.saveTab(tab, force, silent, onDone)
			} else if onDone != nil {
				onDone(false)
			}
		})
		return
	}
	if onDone != nil {
		tab.afterSave = append(tab.afterSave, onDone)
	}
	if tab.saving {
		tab.pendingSave = true
		return
	}

	tab.saving = true
	snap := tab.Editor.Buffer.Snapshot()
	path := tab.Path
	a.savingPaths[tab] = path
	title := tab.Title
	expectedStamp := tab.saved.stamp
	saveFn := a.saveFunc

	go func() {
		if !force && saveFn == nil {
			if curStamp, err := fileio.StatFile(path); err == nil && !curStamp.Same(expectedStamp) {
				choice := ChoiceCancel
				if a.dialogs != nil {
					c, derr := a.dialogs.ConfirmOverwrite(a.ctx, title)
					if derr == nil {
						choice = c
					}
				}
				if choice != ChoiceSave {
					a.post(func() {
						delete(a.savingPaths, tab)
						tab.saving = false
						tab.pendingSave = false
						tab.Conflict.Set(ConflictChanged)
						a.flushAfterSave(tab, false)
					})
					return
				}
			}
		}

		var (
			newStamp fileio.FileStamp
			savedDoc savedDocument
			err      error
		)
		if saveFn != nil {
			written := snapshotBytes(snap)
			newStamp, err = saveFn(path, written)
			if err == nil {
				savedDoc = newSavedDocument(written, snap.Len(), newStamp)
			}
		} else {
			// 流式落盘并同步计算 SHA-256 摘要，避免保存大文档时额外分配整份字节切片
			h := sha256.New()
			var diskLen int64
			newStamp, err = fileio.SaveAtomicWriter(path, func(w io.Writer) (int64, error) {
				bw := bufio.NewWriterSize(w, 64<<10)
				mw := io.MultiWriter(bw, h)
				n, werr := snap.WriteTo(mw)
				if werr != nil {
					return n, werr
				}
				if ferr := bw.Flush(); ferr != nil {
					return n, ferr
				}
				diskLen = n
				return n, nil
			})
			if err == nil {
				var sum [sha256.Size]byte
				h.Sum(sum[:0])
				savedDoc = savedDocument{
					hash:    sum,
					diskLen: int(diskLen),
					textLen: snap.Len(),
					stamp:   newStamp,
				}
			}
		}

		a.post(func() {
			delete(a.savingPaths, tab)
			tab.saving = false
			if err != nil {
				slog.Warn("save failed", "path", path, "err", err)
				tab.pendingSave = false
				a.NotifyStatus(l10n.F("保存失败：%s", err.Error()))
				a.flushAfterSave(tab, false)
				return
			}

			wasDeleted := tab.Conflict.Peek() == ConflictDeleted
			tab.saved = savedDoc
			tab.Conflict.Set(ConflictNone)

			buf := tab.Editor.Buffer
			if buf.Version() == snap.Version() || tab.saved.matches(buf.Snapshot()) {
				buf.MarkSaved()
				tab.Dirty.Set(false)
			} else {
				tab.Dirty.Set(true)
			}

			if a.TabByID(tab.ID) != tab {
				tab.pendingSave = false
				a.flushAfterSave(tab, true)
				return
			}

			if tab.pendingSave {
				tab.pendingSave = false
				a.saveTab(tab, force, silent, nil)
				return
			}

			if !silent {
				a.NotifyStatus(l10n.T("已保存"))
			}
			if wasDeleted {
				a.RefreshWorkspace()
			}
			a.flushAfterSave(tab, true)
		})
	}()
}

func (a *App) flushAfterSave(tab *Tab, ok bool) {
	cbs := tab.afterSave
	tab.afterSave = nil
	for _, cb := range cbs {
		cb(ok)
	}
}

// ReloadTab reloads a tab from disk, discarding unsaved changes and refreshing preview images.
func (a *App) ReloadTab(tab *Tab) {
	if tab == nil {
		return
	}
	path := tab.Path
	go func() {
		res, err := fileio.ReadFile(path)
		a.post(func() {
			if tab.Path != path || a.TabByID(tab.ID) != tab {
				return
			}
			if err != nil {
				slog.Warn("reload file failed", "path", path, "err", err)
				if errors.Is(err, os.ErrNotExist) {
					tab.Conflict.Set(ConflictDeleted)
					tab.Dirty.Set(true)
				}
				a.NotifyStatus(l10n.F("重载失败：%s", err.Error()))
				return
			}
			a.applyDiskReload(tab, res, l10n.F("已从磁盘重载 %s", tab.Title))
		})
	}()
}

func (a *App) applyDiskReload(tab *Tab, res fileio.ReadResult, toast string) {
	a.cancelAutoSave(tab)
	text := string(res.Content)
	buf := tab.Editor.Buffer
	buf.Reset(text)
	tab.lastTextVer = buf.Version()
	tab.saved = newSavedDocument(res.Content, buf.Len(), res.Stamp)
	tab.readOnly = res.ReadOnly
	tab.Dirty.Set(false)
	tab.Conflict.Set(ConflictNone)
	a.parseOutlineNow(tab)
	if toast != "" {
		a.NotifyStatus(toast)
	}
}

// RequestCloseTab closes a tab immediately if clean, or opens an unsaved-file prompt when dirty.
func (a *App) RequestCloseTab(id string) {
	tab := a.TabByID(id)
	if tab == nil {
		return
	}
	if !tab.Dirty.Peek() {
		a.removeTab(tab.ID)
		return
	}
	if a.UnsavedPrompt.Peek() != nil {
		return
	}
	a.UnsavedPrompt.Set(&UnsavedPrompt{
		Kind:   UnsavedCloseTab,
		Titles: []string{tab.Title},
		Saving: ui.NewSignal(false),
		tabID:  tab.ID,
	})
}

// HasDirtyTabs reports whether any open tab has unsaved changes.
func (a *App) HasDirtyTabs() bool {
	for _, tab := range a.Tabs.Peek() {
		if tab.Dirty.Peek() {
			return true
		}
	}
	return false
}

// ConfirmCloseWindow shows a single aggregated prompt for all dirty tabs and calls allowClose when safe to close.
func (a *App) ConfirmCloseWindow(allowClose func()) {
	var dirtyTabs []*Tab
	var titles []string
	for _, tab := range a.Tabs.Peek() {
		if tab.Dirty.Peek() {
			dirtyTabs = append(dirtyTabs, tab)
			titles = append(titles, tab.Title)
		}
	}
	if len(dirtyTabs) == 0 {
		allowClose()
		return
	}
	if a.closing {
		return
	}
	if cur := a.UnsavedPrompt.Peek(); cur != nil && cur.Saving.Peek() {
		return
	}
	if a.SettingsOpen.Peek() {
		a.CloseSettings()
	}
	a.closing = true
	a.UnsavedPrompt.Set(&UnsavedPrompt{
		Kind:       UnsavedCloseApp,
		Titles:     titles,
		Saving:     ui.NewSignal(false),
		dirtyTabs:  dirtyTabs,
		allowClose: allowClose,
	})
}

// ResolveUnsavedPrompt applies the user's choice for the active unsaved-file prompt.
func (a *App) ResolveUnsavedPrompt(choice ConfirmChoice) {
	prompt := a.UnsavedPrompt.Peek()
	if prompt == nil || prompt.Saving.Peek() {
		return
	}
	switch choice {
	case ChoiceCancel:
		a.UnsavedPrompt.Set(nil)
		a.closing = false
	case ChoiceDiscard:
		a.UnsavedPrompt.Set(nil)
		if prompt.Kind == UnsavedCloseTab {
			if cur := a.TabByID(prompt.tabID); cur != nil {
				a.removeTab(cur.ID)
			}
			return
		}
		if prompt.allowClose != nil {
			prompt.allowClose()
		}
	case ChoiceSave:
		prompt.Saving.Set(true)
		if prompt.Kind == UnsavedCloseTab {
			cur := a.TabByID(prompt.tabID)
			if cur == nil {
				a.UnsavedPrompt.Set(nil)
				return
			}
			a.saveTab(cur, false, false, func(ok bool) {
				if a.UnsavedPrompt.Peek() == prompt {
					a.UnsavedPrompt.Set(nil)
				}
				if ok {
					a.removeTab(cur.ID)
				}
			})
			return
		}
		a.saveTabsSequentially(prompt.dirtyTabs, 0, func(allOK bool) {
			if a.UnsavedPrompt.Peek() == prompt {
				a.UnsavedPrompt.Set(nil)
			}
			if allOK {
				if prompt.allowClose != nil {
					prompt.allowClose()
				}
				return
			}
			a.closing = false
		})
	}
}

func (a *App) saveTabsSequentially(tabs []*Tab, idx int, done func(allOK bool)) {
	if idx >= len(tabs) {
		done(true)
		return
	}
	tab := tabs[idx]
	if a.TabByID(tab.ID) != tab || !tab.Dirty.Peek() {
		a.saveTabsSequentially(tabs, idx+1, done)
		return
	}
	a.saveTab(tab, false, false, func(ok bool) {
		if !ok {
			done(false)
			return
		}
		a.saveTabsSequentially(tabs, idx+1, done)
	})
}

func (a *App) removeTab(id string) {
	tabs := a.Tabs.Peek()
	idx := -1
	for i, tab := range tabs {
		if tab.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	removed := tabs[idx]
	if removed.outlineTimer != nil {
		removed.outlineTimer.Stop()
		removed.outlineTimer = nil
	}
	a.cancelAutoSave(removed)
	a.unwatchTabDir(removed.Path)
	removed.outlineSource = editor.Snapshot{}
	removed.afterSave = nil
	if removed.Editor != nil {
		removed.Editor.ReleaseRenderCache()
	}
	if removed.Outline != nil {
		removed.Outline.Set(markdown.OutlineIndex{})
	}

	next := make([]*Tab, 0, len(tabs)-1)
	next = append(next, tabs[:idx]...)
	next = append(next, tabs[idx+1:]...)
	a.Tabs.Set(next)

	if a.ActiveTabID.Peek() == removed.ID {
		if len(next) == 0 {
			a.ActiveTabID.Set("")
			a.SidebarOpen.Set(true)
			a.setImmersiveMode(false)
		} else if idx < len(next) {
			a.SelectTab(next[idx].ID)
		} else {
			a.SelectTab(next[len(next)-1].ID)
		}
	}
}
