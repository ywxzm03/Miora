package ui

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/export"
	"mdx/internal/l10n"
	"mdx/internal/platform"
	"mdx/internal/settings"
)

const (
	fileFooterHeight = 40
	folderMenuWidth  = 204
	createFile       = "新建文件"
	createFolder     = "新建文件夹"
)

var fileFooterHover = s.Hover(s.Background(appPalette.SelectionBg))

// fileFooterView 在文件页底部悬浮时显示工作区切换和文件操作
func fileFooterView(a *app.App, hovered func() bool, restoreFocus func()) {
	c := ui.Current()
	folderMenu := ui.NewSignal(false)
	actionsMenu := ui.NewSignal(false)

	restoreAfterMenu := func(on, prev bool) {
		if !prev || on {
			return
		}
		c.Post(func() {
			if folderMenu.Peek() || actionsMenu.Peek() {
				return
			}
			restoreFocus()
		})
	}
	ui.Watch(folderMenu.Get, restoreAfterMenu)
	ui.Watch(actionsMenu.Get, restoreAfterMenu)

	ui.Box().Style(s.Width(s.Fill), s.Height(fileFooterHeight), s.NoShrink(true)).Children(func() {
		// 菜单在工具栏上方打开，指针移入菜单后仍需保留锚点
		ui.Show(func() bool { return hovered() || folderMenu.Get() || actionsMenu.Get() }, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(appPalette.SidebarBg),
				s.BorderWidth(1, 0, 0, 0), s.BorderStyle(s.Solid), s.BorderColor(appPalette.BorderSubtle),
			).Children(func() {
				fileFolderMenu(a, folderMenu)
				fileActionsMenu(c, a, actionsMenu)
			})
		})
	})
}

func fileFolderMenu(a *app.App, open *ui.Signal[bool]) {
	c := ui.Current()
	ui.Box().Label(l10n.T("切换文件夹")).Style(
		s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 12),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		fileFooterHover,
	).PopoverMenuButton(func(m *ui.Menu) {
		stylePopoverMenu(m)
		m.MaxWidth(folderMenuWidth).Style(s.Width(folderMenuWidth))
		m.ItemStyle(s.Padding(0, 12), s.MinHeight(0))
		root := a.WorkspaceRoot.Peek()
		recent := a.RecentDirs.Get()
		subtitleSize := c.Theme().FontSize - 1
		singleLine := s.Of(s.SingleLine(true), s.Ellipsis("..."))
		for _, dir := range recent {
			name := filepath.Base(dir)
			m.Item(name).ID(dir).Subtitle(dir).Radio(dir == root).Content(func(item ui.MenuItemContent) {
				muted := func() s.Color {
					if item.Highlighted.Get() {
						return s.Palette.AccentText
					}
					return s.Palette.TextMuted
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Padding(3, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(name).Style(singleLine)
						ui.Text(dir).Style(singleLine, s.FontSize(subtitleSize), s.TextColor(muted))
					})
					recentRemoveButton(dir, func() bool { return false }, muted, func() {
						a.RemoveRecentDir(dir)
					})
				})
			}).OnClick(func() {
				if dir != root {
					a.OpenFolderPath(dir)
				}
			})
		}
		if len(recent) > 0 {
			m.Separator()
		}
		m.Item(l10n.T("打开文件夹…")).Content(func(ui.MenuItemContent) {
			ui.Box().Style(s.MinHeight(25), s.Justify(s.Center)).Children(func() {
				ui.Text(l10n.T("打开文件夹…"))
			})
		}).OnClick(a.OpenFolderDialog)
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop},
	}).Children(func() {
		ui.Text(func() string {
			if root := a.WorkspaceRoot.Get(); root != "" {
				return filepath.Base(root)
			}
			return l10n.T("打开文件夹")
		}).Style(
			s.Width(s.Fill), s.FontSize(13), s.TextAlign(s.Center),
			s.SingleLine(true), s.Ellipsis("..."), s.TextColor(appPalette.TextSecondary),
		)
	})
}

func fileActionsMenu(c *ui.Context, a *app.App, open *ui.Signal[bool]) {
	ui.Box().Label(l10n.T("文件操作")).Style(
		s.Width(fileFooterHeight), s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0, 0, 0, 1), s.BorderStyle(s.Solid), s.BorderColor(appPalette.BorderSubtle),
		s.TextColor(appPalette.TextSecondary), s.Cursor(s.CursorPointer), fileFooterHover,
	).PopoverMenuButton(func(m *ui.Menu) {
		stylePopoverMenu(m)
		root := a.WorkspaceRoot.Peek()
		fileCreateMenuItems(m, a, fileFooterCreateBaseDir(a, root))
		m.Separator()
		m.Item(l10n.T("打开文件")).Shortcut(ui.Cmd, ui.KeyO).OnClick(a.OpenFilesDialog)
		m.Item(l10n.T("打开文件夹")).Shortcut(ui.Cmd|ui.Shift, ui.KeyO).OnClick(a.OpenFolderDialog)
		m.Separator()

		path, relative := workspaceActionPath(a, root)
		m.Item(l10n.T("复制路径")).Shortcut(ui.Cmd|ui.Shift, ui.KeyC).Disabled(path == "").OnClick(func() { c.WriteClipboard(path) })
		m.Item(l10n.T("复制相对路径")).Disabled(path == "").OnClick(func() { c.WriteClipboard(relative) })
		m.Separator()
		m.Item(platform.FileManagerActionLabel()).Disabled(path == "").OnClick(func() {
			if err := openInFileManager(path, path == root); err != nil {
				a.NotifyStatus(l10n.F("打开位置失败：%s", err.Error()))
			}
		})
		m.Separator()
		exportPath := exportActionPath(a)
		m.Submenu(l10n.T("导出"), func(sub *ui.Menu) {
			stylePopoverMenu(sub)
			sub.Item("PDF").OnClick(func() {
				a.ExportFile(exportPath, export.FormatPDF)
			})
			sub.Item("HTML").OnClick(func() {
				a.ExportFile(exportPath, export.FormatHTML)
			})
		}).Disabled(exportPath == "" || a.Exporting.Peek())
		m.Item(l10n.T("设置")).Shortcut(ui.Cmd, ui.KeyComma).OnClick(func() {
			a.OpenSettings(settings.SectionGeneral)
		})
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop, Align: s.End},
	}).Children(func() {
		ui.Icon(iconFileActions).Style(s.Width(16), s.Height(16))
	})
}

// fileFooterCreateBaseDir 返回新建操作的目标目录。
func fileFooterCreateBaseDir(a *app.App, root string) string {
	if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok {
		if target.IsDir {
			return target.Path
		}
		return filepath.Dir(target.Path)
	}
	if tab := a.ActiveTab(); tab != nil {
		return filepath.Dir(tab.Path)
	}
	return root
}

// workspaceActionPath 优先使用工作区中的当前文件，否则使用工作区根目录
func workspaceActionPath(a *app.App, root string) (path, relative string) {
	if root == "" {
		return "", ""
	}
	if tab := a.ActiveTab(); tab != nil {
		if rel, err := filepath.Rel(root, tab.Path); err == nil && filepath.IsLocal(rel) {
			return tab.Path, rel
		}
	}
	return root, "."
}

func exportActionPath(a *app.App) string {
	if tab := a.ActiveTab(); tab != nil {
		return tab.Path
	}
	if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok && !target.IsDir {
		return target.Path
	}
	return ""
}
