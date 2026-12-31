package app

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/fileio"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

// OpenSettings opens or focuses the Settings window at the specified section.
func (a *App) OpenSettings(section settings.Section) {
	a.SettingsSection.Set(section)
	a.SettingsOpen.Set(true)
	if a.onSettingsWindowChanged != nil {
		a.onSettingsWindowChanged(true)
	}
}

// CloseSettings closes the Settings window and restores any paused menu shortcuts.
func (a *App) CloseSettings() {
	a.SetRecordingShortcut(false)
	if !a.SettingsOpen.Peek() {
		return
	}
	a.SettingsOpen.Set(false)
	if a.onSettingsWindowChanged != nil {
		a.onSettingsWindowChanged(false)
	}
}

// SelectSettingsSection switches the active settings section.
func (a *App) SelectSettingsSection(section settings.Section) {
	a.SetRecordingShortcut(false)
	a.SettingsSection.Set(section)
}

// SetRecordingShortcut pauses or resumes native menu shortcuts while recording a key binding.
func (a *App) SetRecordingShortcut(recording bool) {
	if a.RecordingShortcut.Peek() == recording {
		return
	}
	a.RecordingShortcut.Set(recording)
	if a.onShortcutsChanged != nil {
		a.onShortcutsChanged(a.Settings.Peek(), recording)
	}
}

// SetShortcut updates a single shortcut binding after checking for conflicts.
func (a *App) SetShortcut(id settings.ActionID, accel string) error {
	if _, ok := settings.SpecByID(id); !ok {
		return fmt.Errorf(l10n.T("未知的快捷键项：%s"), id)
	}
	cur := a.Settings.Peek()
	norm := settings.NormalizeAccelerator(accel)
	if conflict, ok := cur.ConflictWith(id, norm); ok {
		return fmt.Errorf(l10n.T("已被「%s」占用"), l10n.T(conflict.Label))
	}
	if cur.Shortcut(id) == norm {
		return nil
	}
	next := cur.Clone()
	next.Shortcuts[id] = norm
	a.applySettings(next, true)
	return nil
}

// ResetShortcut restores a single action back to its default shortcut.
func (a *App) ResetShortcut(id settings.ActionID) error {
	spec, ok := settings.SpecByID(id)
	if !ok {
		return nil
	}
	if err := a.SetShortcut(id, spec.Default); err != nil {
		a.NotifyStatus(l10n.F("无法恢复默认：%s", err.Error()))
		return err
	}
	return nil
}

// SyncLanguage refreshes the active UI language from the saved preference and current system locale.
func (a *App) SyncLanguage() {
	a.Lang.Set(l10n.ApplyPreference(a.Settings.Peek().General.Language))
}

// UpdateGeneralConfig updates general preferences and applies side effects.
func (a *App) UpdateGeneralConfig(mutate func(*settings.GeneralConfig)) {
	cur := a.Settings.Peek()
	next := cur.Clone()
	mutate(&next.General)
	a.applySettings(next, false)
	applied := a.Settings.Peek().General
	if a.TypewriterMode.Peek() != applied.TypewriterMode {
		a.TypewriterMode.Set(applied.TypewriterMode)
	}
	a.reconcileAutoSave(cur.General.AutoSave, applied.AutoSave)
	if cur.General.Language != applied.Language {
		a.SyncLanguage()
		if a.onLanguageChanged != nil {
			a.onLanguageChanged(applied.Language)
		}
	}
	if cur.General.Theme != applied.Theme && a.onThemeChanged != nil {
		a.onThemeChanged(applied.Theme)
	}
}

// UpdateUpdateConfig updates automatic update preferences and persists them.
func (a *App) UpdateUpdateConfig(mutate func(*settings.UpdateConfig)) {
	cur := a.Settings.Peek()
	next := cur.Clone()
	mutate(&next.Updates)
	a.applySettings(next, false)
	applied := a.Settings.Peek().Updates
	if cur.Updates.AutoCheck != applied.AutoCheck {
		a.rescheduleAutoUpdateCheck()
	}
	if !cur.Updates.AutoDownload && applied.AutoDownload {
		st := a.UpdateState.Peek()
		if st.Phase == UpdateAvailable && st.CanSelfApply {
			a.InstallAvailableUpdate(false)
		}
	}
}

func (a *App) reconcileAutoSave(wasOn, isOn bool) {
	if wasOn == isOn {
		return
	}
	for _, tab := range a.Tabs.Peek() {
		if isOn {
			if a.canAutoSave(tab) {
				a.scheduleAutoSave(tab)
			}
		} else {
			a.cancelAutoSave(tab)
		}
	}
}

// ResetAllShortcuts restores all shortcuts to their defaults.
func (a *App) ResetAllShortcuts() {
	next := a.Settings.Peek().Clone()
	next.Shortcuts = settings.Default().Shortcuts
	a.applySettings(next, true)
	a.NotifyStatus(l10n.T("已恢复全部默认快捷键"))
}

func (a *App) applySettings(next settings.Settings, shortcutsChanged bool) {
	next = next.Normalized()
	a.Settings.Set(next)
	if shortcutsChanged && a.onShortcutsChanged != nil {
		a.onShortcutsChanged(next, a.RecordingShortcut.Peek())
	}
	if a.settingsStore == nil {
		return
	}
	snapshot := next.Clone()
	previous := a.settingsSaveDone
	done := make(chan struct{})
	a.settingsSaveDone = done
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		if a.ctx.Err() != nil {
			return
		}
		if err := a.settingsStore.Save(snapshot); err != nil {
			slog.Warn("save settings failed", "err", err)
		}
	}()
}

// ExportActiveTab exports the currently active tab to HTML or PDF.
func (a *App) ExportActiveTab(format export.Format) {
	tab := a.ActiveTab()
	if tab == nil {
		a.NotifyStatus(l10n.T("请先打开一个 Markdown 文档"))
		return
	}
	a.ExportFile(tab.Path, format)
}

// ExportFile prompts for a destination path and exports the specified Markdown file to HTML or PDF.
// If the file is currently open in a tab, its live buffer content (including unsaved edits) is exported.
func (a *App) ExportFile(path string, format export.Format) {
	if strings.TrimSpace(path) == "" {
		a.NotifyStatus(l10n.T("请先打开一个 Markdown 文档"))
		return
	}
	if a.Exporting.Peek() {
		a.NotifyStatus(l10n.T("正在导出中，请稍候…"))
		return
	}
	saver, ok := a.dialogs.(SaveFileDialog)
	if !ok {
		a.NotifyStatus(l10n.T("当前平台暂不支持保存对话框"))
		return
	}

	ext := format.Extension()
	fileName := filepath.Base(path)
	baseName := strings.TrimSuffix(fileName, filepath.Ext(fileName))
	if baseName == "" {
		baseName = "document"
	}
	sourceDir := filepath.Dir(path)
	defaultPath := filepath.Join(sourceDir, baseName+"."+ext)

	// 已打开的标签页优先使用内存缓冲区，保留未保存修改
	var (
		inMemory   bool
		memoryText string
	)
	if tab := a.TabByID(path); tab != nil {
		inMemory = true
		memoryText = tab.Editor.Buffer.Snapshot().String()
	}

	go func() {
		outPath, err := saver.SaveFile(a.ctx, SaveDialogOptions{
			Title:       l10n.F("导出为 %s", format.Label()),
			DefaultPath: defaultPath,
			FilterName:  format.Label(),
			Extension:   ext,
		})
		if err != nil {
			slog.Warn("export save dialog failed", "err", err)
			a.post(func() { a.NotifyStatus(l10n.F("导出失败：%s", err.Error())) })
			return
		}
		if strings.TrimSpace(outPath) == "" {
			return
		}
		if !strings.EqualFold(filepath.Ext(outPath), "."+ext) {
			outPath += "." + ext
		}

		a.post(func() {
			a.Exporting.Set(true)
			a.NotifyStatus(l10n.F("正在导出为 %s…", format.Label()))
		})

		markdown := memoryText
		if !inMemory {
			res, readErr := fileio.ReadFile(path)
			if readErr != nil {
				slog.Warn("read export source failed", "path", path, "err", readErr)
				a.post(func() {
					a.Exporting.Set(false)
					a.NotifyStatus(l10n.F("读取文件失败：%s", readErr.Error()))
				})
				return
			}
			markdown = string(res.Content)
		}

		err = a.exporter.Export(a.ctx, export.Request{
			Title:      baseName,
			Markdown:   markdown,
			SourceDir:  sourceDir,
			OutputPath: outPath,
			Format:     format,
			PageSize:   "A4",
		})

		a.post(func() {
			a.Exporting.Set(false)
			if err != nil {
				slog.Warn("document export failed", "format", format, "err", err)
				a.NotifyStatus(err.Error())
				return
			}
			a.NotifyStatus(l10n.F("已导出：%s", filepath.Base(outPath)))
		})
	}()
}
