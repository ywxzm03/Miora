package ui

import (
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/export"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

const (
	fileFooterHeight = 40
	folderMenuWidth  = 204
	createFile       = "新建文件"
	createFolder     = "新建文件夹"
)

var (
	fileFooterMotion = s.Of(
		ui.Animate(&ui.Transition{
			Pose:         true,
			Opacity:      true,
			Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: 150 * time.Millisecond,
			ExitEase:     ui.EaseOut,
		}),
		s.Enter(s.Translate(0, 6), s.Opacity(0)),
		s.Exit(s.Translate(0, 6), s.Opacity(0)),
	)
	fileFooterButtonMotion = ui.Animate(&ui.Transition{
		Colors:    true,
		Pose:      true,
		Animation: ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut},
	})
	fileFooterHover = s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary))
	fileFooterPress = s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.96))
)

func fileFooterButtonStyle(open *ui.Signal[bool], base s.Attr) s.Attr {
	return s.Of(
		base,
		fileFooterButtonMotion,
		s.Dynamic(func() s.Attr {
			if open.Get() {
				return s.Of(s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(appPalette.TextSecondary), fileFooterHover)
		}),
		fileFooterPress,
	)
}

// fileFooterView 在文件页底部显示导入/新建、最近打开和文件操作三段工具栏。
// 当侧栏为空时常驻显示，有条目后仅在悬停侧栏下部或菜单展开时显示。
func fileFooterView(a *app.App, hovered func() bool, restoreFocus func()) {
	c := ui.Current()
	addMenu := ui.NewSignal(false)
	recentMenu := ui.NewSignal(false)
	actionsMenu := ui.NewSignal(false)

	restoreAfterMenu := func(on, prev bool) {
		if !prev || on {
			return
		}
		c.Post(func() {
			if addMenu.Peek() || recentMenu.Peek() || actionsMenu.Peek() {
				return
			}
			restoreFocus()
		})
	}
	ui.Watch(addMenu.Get, restoreAfterMenu)
	ui.Watch(recentMenu.Get, restoreAfterMenu)
	ui.Watch(actionsMenu.Get, restoreAfterMenu)

	// 用单键 For 挂载底栏，隐藏未结束时再次悬停会从当前位置平滑反向滑回。
	footerItems := ui.NewMemoFunc(func() []struct{} {
		if !a.HasRoots.Get() || hovered() || addMenu.Get() || recentMenu.Get() || actionsMenu.Get() {
			return []struct{}{{}}
		}
		return nil
	}, func(a, b []struct{}) bool { return len(a) == len(b) })

	ui.Box().Style(s.Width(s.Fill), s.Height(fileFooterHeight), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
		ui.For(footerItems, func(struct{}) string { return "footer" }, func(struct{}) {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Padding(4, 8), s.Gap(4), s.Align(s.Center),
				s.BorderWidth(1, 0, 0, 0), s.BorderStyle(s.Solid), s.BorderColor(appPalette.Hairline),
				fileFooterMotion,
			).Children(func() {
				fileAddMenu(a, addMenu)
				fileRecentMenu(a, recentMenu)
				fileActionsMenu(a, actionsMenu)
			})
		})
	})
}

func fileAddMenu(a *app.App, open *ui.Signal[bool]) {
	base := s.Of(
		s.Width(30), s.Height(30), s.Radius(appPalette.RowRadius), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	)
	ui.Box().Label(l10n.T("导入与新建")).Tooltip(l10n.T("导入与新建")).Style(
		fileFooterButtonStyle(open, base),
	).PopoverMenuButton(func(m *ui.Menu) {
		stylePopoverMenu(m)
		fileImportAndCreateMenuItems(m, a)
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 4},
	}).Children(func() {
		ui.Icon(icons.Plus).Style(s.Width(15), s.Height(15))
	})
}

func fileRecentMenu(a *app.App, open *ui.Signal[bool]) {
	c := ui.Current()
	base := s.Of(
		s.Grow(1), s.MinWidth(0), s.Height(30), s.Padding(0, 10), s.Radius(appPalette.RowRadius),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	)
	ui.Box().Label(l10n.T("最近打开")).Style(
		fileFooterButtonStyle(open, base),
	).PopoverMenuButton(func(m *ui.Menu) {
		stylePopoverMenu(m)
		m.MaxWidth(folderMenuWidth).Style(s.Width(folderMenuWidth))
		m.ItemStyle(s.Padding(0, 12), s.MinHeight(0))
		recent := a.RecentItems.Get()
		if len(recent) == 0 {
			m.Item(l10n.T("暂无最近打开")).Disabled(true).Content(func(ui.MenuItemContent) {
				ui.Box().Style(s.MinHeight(28), s.Justify(s.Center)).Children(func() {
					ui.Text(l10n.T("暂无最近打开")).Style(s.FontSize(12.5), s.TextColor(appPalette.TextMuted))
				})
			})
			return
		}
		subtitleSize := c.Theme().FontSize - 1
		singleLine := s.Of(s.SingleLine(true), s.Ellipsis("..."))
		for _, entry := range recent {
			itemPath := entry.Path
			isDir := entry.IsDir
			name := filepath.Base(itemPath)
			if name == "." || name == string(filepath.Separator) {
				name = itemPath
			}
			m.Item(name).ID(itemPath).Subtitle(itemPath).Content(func(item ui.MenuItemContent) {
				muted := func() s.Color {
					if item.Highlighted.Get() {
						return s.Palette.AccentText
					}
					return s.Palette.TextMuted
				}
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Padding(3, 0)).Children(func() {
					icon := icons.Doc
					if isDir {
						icon = icons.Folder
					}
					ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(muted), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(name).Style(singleLine)
						ui.Text(itemPath).Style(singleLine, s.FontSize(subtitleSize), s.TextColor(muted))
					})
					recentRemoveButton(itemPath, muted, func() {
						a.RemoveRecentItem(itemPath)
					})
				})
			}).OnClick(func() {
				a.OpenRecentItem(itemPath)
			})
		}
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop, Offset: 4},
	}).Children(func() {
		ui.Text(l10n.T("最近打开")).Style(
			s.Width(s.Fill), s.FontSize(12.5), s.FontWeight(s.Weight(500)), s.TextAlign(s.Center),
			s.SingleLine(true), s.Ellipsis("..."),
		)
	})
}

func recentRemoveButton(path string, color func() s.Color, onRemove func()) {
	hovered := ui.NewSignal(false)
	ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true)).OnHover(hovered.Set).Children(func() {
		ui.Show(hovered, func() {
			ui.Box().Role(ui.RoleButton).Label(l10n.F("从最近打开移除 %s", path)).Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(6), s.Cursor(s.CursorPointer), s.Background(s.RGBA(127, 127, 127, 0.16)),
			).OnClick(onRemove).Children(func() {
				ui.Icon(icons.Close).Style(s.Width(12), s.Height(12), s.TextColor(color))
			})
		})
	})
}

func fileActionsMenu(a *app.App, open *ui.Signal[bool]) {
	base := s.Of(
		s.Width(30), s.Height(30), s.Radius(appPalette.RowRadius), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
	)
	ui.Box().Label(l10n.T("文件操作")).Style(
		fileFooterButtonStyle(open, base),
	).PopoverMenuButton(func(m *ui.Menu) {
		stylePopoverMenu(m)
		m.Item(l10n.T("打开文件")).Shortcut(ui.Cmd, ui.KeyO).OnClick(a.OpenFilesDialog)
		m.Item(l10n.T("打开文件夹")).Shortcut(ui.Cmd|ui.Shift, ui.KeyO).OnClick(a.OpenFolderDialog)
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
		Open: open, Placement: ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 4},
	}).Children(func() {
		ui.Icon(icons.FileActions).Style(s.Width(15), s.Height(15))
	})
}

func exportActionPath(a *app.App) string {
	if tab := a.ActiveTab(); tab != nil {
		return tab.Path
	}
	if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok && !target.IsDir && !target.Missing {
		return target.Path
	}
	return ""
}
