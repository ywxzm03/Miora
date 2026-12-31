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

func (a *App) canAutoSave(tab *Tab) bool {
	return tab != nil &&
		tab.Dirty.Peek() &&
		!tab.readOnly &&
		tab.Conflict.Peek() == ConflictNone
}

// FlushAutoSave 在自动保存开启时，立即将所有可写且无冲突的脏标签写入磁盘
func (a *App) FlushAutoSave() {
	if !a.Settings.Peek().General.AutoSave {
		return
	}
	for _, tab := range a.Tabs.Peek() {
		if a.canAutoSave(tab) {
			a.saveTab(tab, false, true, nil)
		}
	}
}

func (a *App) scheduleAutoSave(tab *Tab) {
	if tab == nil {
		return
	}
	// 1. 重置编辑停顿防抖定时器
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
			a.runScheduledAutoSave(tab)
		})
	})

	// 2. 首次变脏时启动连续输入兜底定时器，持续编辑期间不重置
	if tab.autoSaveMaxTimer == nil {
		tab.autoSaveMaxGen++
		maxGen := tab.autoSaveMaxGen
		tab.autoSaveMaxTimer = time.AfterFunc(a.autoSaveMaxWait, func() {
			a.post(func() {
				if a.TabByID(tab.ID) != tab || tab.autoSaveMaxGen != maxGen {
					return
				}
				a.runScheduledAutoSave(tab)
			})
		})
	}
}

func (a *App) runScheduledAutoSave(tab *Tab) {
	if !a.Settings.Peek().General.AutoSave || !a.canAutoSave(tab) {
		a.cancelAutoSave(tab)
		return
	}
	a.saveTab(tab, false, true, nil)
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
	tab.autoSaveMaxGen++
	if tab.autoSaveMaxTimer != nil {
		tab.autoSaveMaxTimer.Stop()
		tab.autoSaveMaxTimer = nil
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
		// 仅当写盘期间正文有新改动或升级为强制覆盖时，才排期补写下一轮
		if tab.Editor.Buffer.Version() != tab.savingVer || (force && !tab.savingForce) {
			if !tab.pendingSave {
				tab.pendingSave = true
				tab.pendingForce = force
				tab.pendingSilent = silent
			} else {
				tab.pendingForce = tab.pendingForce || force
				tab.pendingSilent = tab.pendingSilent && silent
			}
		} else if !silent {
			tab.savingSilent = false
		}
		return
	}

	tab.saving = true
	snap := tab.Editor.Buffer.Snapshot()
	tab.savingVer = snap.Version()
	tab.savingForce = force
	tab.savingSilent = silent
	path := tab.Path
	a.savingPaths[tab] = path
	title := tab.Title
	expectedStamp := tab.saved.stamp
	saveFn := a.saveFunc

	a.ioWG.Add(1)
	go func() {
		defer a.ioWG.Done()
		if !force && saveFn == nil {
			if curStamp, err := fileio.StatFile(path); err == nil && !curStamp.Same(expectedStamp) {
				choice := ChoiceCancel
				// 自动保存遇外部冲突时不弹模态框抢焦点，静默标记冲突交由横幅处理
				if !silent && a.dialogs != nil {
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
						tab.pendingForce = false
						tab.pendingSilent = false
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
			wasSilent := tab.savingSilent
			if err != nil {
				slog.Warn("save failed", "path", path, "err", err)
				tab.pendingSave = false
				tab.pendingForce = false
				tab.pendingSilent = false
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
				tab.pendingForce = false
				tab.pendingSilent = false
				a.flushAfterSave(tab, true)
				return
			}

			if tab.pendingSave {
				nextForce, nextSilent := tab.pendingForce, tab.pendingSilent
				tab.pendingSave = false
				tab.pendingForce = false
				tab.pendingSilent = false
				a.saveTab(tab, nextForce, nextSilent, nil)
				return
			}

			if !wasSilent {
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

// RequestCloseTab closes a tab immediately if clean, flushes it silently when AutoSave is enabled,
// or opens an unsaved-file prompt when manual confirmation is required.
func (a *App) RequestCloseTab(id string) {
	tab := a.TabByID(id)
	if tab == nil || a.closing {
		return
	}
	if !tab.Dirty.Peek() {
		a.removeTab(tab.ID)
		return
	}
	if a.UnsavedPrompt.Peek() != nil {
		return
	}
	if a.Settings.Peek().General.AutoSave && a.canAutoSave(tab) {
		if tab.closing {
			return
		}
		a.autoSaveAndCloseTab(tab)
		return
	}
	a.openCloseTabPrompt(tab)
}

func (a *App) autoSaveAndCloseTab(tab *Tab) {
	tab.closing = true
	a.saveTab(tab, false, true, func(ok bool) {
		tab.closing = false
		if a.TabByID(tab.ID) != tab || a.closing {
			return
		}
		if ok && !tab.Dirty.Peek() {
			a.removeTab(tab.ID)
			return
		}
		// 写盘期间如有新输入且仍满足自动保存条件，追写一次后再关闭
		if ok && a.Settings.Peek().General.AutoSave && a.canAutoSave(tab) {
			a.autoSaveAndCloseTab(tab)
			return
		}
		if a.UnsavedPrompt.Peek() == nil {
			a.openCloseTabPrompt(tab)
		}
	})
}

func (a *App) openCloseTabPrompt(tab *Tab) {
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

// ConfirmCloseWindow flushes auto-savable dirty tabs when AutoSave is enabled, then prompts for
// any remaining dirty tabs or calls allowClose when safe to close.
func (a *App) ConfirmCloseWindow(allowClose func()) {
	dirtyTabs := a.collectDirtyTabs()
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

	if !a.Settings.Peek().General.AutoSave {
		a.openCloseAppPrompt(dirtyTabs, allowClose)
		return
	}

	var autoSaveTabs []*Tab
	for _, tab := range dirtyTabs {
		if a.canAutoSave(tab) {
			autoSaveTabs = append(autoSaveTabs, tab)
		}
	}
	if len(autoSaveTabs) == 0 {
		a.openCloseAppPrompt(dirtyTabs, allowClose)
		return
	}

	// 清除先前可能打开的单标签确认框，进入统一退出刷盘流程
	a.UnsavedPrompt.Set(nil)
	remaining := len(autoSaveTabs)
	onOneDone := func(_ bool) {
		remaining--
		if remaining > 0 {
			return
		}
		a.finishAutoSaveBeforeClose(allowClose)
	}
	for _, tab := range autoSaveTabs {
		a.saveTab(tab, false, true, onOneDone)
	}
}

func (a *App) finishAutoSaveBeforeClose(allowClose func()) {
	remainingDirty := a.collectDirtyTabs()
	if len(remainingDirty) == 0 {
		allowClose()
		return
	}
	a.openCloseAppPrompt(remainingDirty, allowClose)
}

func (a *App) collectDirtyTabs() []*Tab {
	var dirtyTabs []*Tab
	for _, tab := range a.Tabs.Peek() {
		if tab.Dirty.Peek() {
			dirtyTabs = append(dirtyTabs, tab)
		}
	}
	return dirtyTabs
}

func (a *App) openCloseAppPrompt(dirtyTabs []*Tab, allowClose func()) {
	titles := make([]string, len(dirtyTabs))
	for i, tab := range dirtyTabs {
		titles[i] = tab.Title
	}
	a.UnsavedPrompt.Set(&UnsavedPrompt{
		Kind:       UnsavedCloseApp,
		Titles:     titles,
		Saving:     ui.NewSignal(false),
		dirtyTabs:  dirtyTabs,
		allowClose: allowClose,
	})
	if a.onRevealWindow != nil {
		a.onRevealWindow()
	}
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
	removed.closing = false
	removed.outlineSource = editor.Snapshot{}
	a.flushAfterSave(removed, false)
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
