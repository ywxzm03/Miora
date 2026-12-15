package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/l10n"
	"mdx/internal/workspace"
)

const (
	fileRowDoubleClickWindow = 200 * time.Millisecond
	fileFolderRowHeight      = float32(36)
	fileDocumentRowHeight    = float32(38)
)

var fileTreeFoldTransition = &ui.Transition{
	Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
}

var fileTreeFoldStyle = s.Of(
	ui.Animate(fileTreeFoldTransition),
	s.Enter(s.Collapse(true)),
	s.Exit(s.Collapse(true)),
)

type fileRowClickTracker struct {
	path string
	at   time.Time
}

// isDoubleClick 以固定短时间窗口判定双击，避免文件夹连续展开/收起误触重命名
func (t *fileRowClickTracker) isDoubleClick(path string, ev ui.PointerEvent) bool {
	if ev.Kind != ui.PointerRelease || ev.Button != 0 {
		return false
	}
	now := time.Now()
	if t.path == path {
		if now.Sub(t.at) <= fileRowDoubleClickWindow {
			t.path = ""
			return true
		}
		t.at = now
		return false
	}
	if ev.Clicks >= 2 {
		t.path = ""
		return true
	}
	t.path, t.at = path, now
	return false
}

func fileTreeView(a *app.App, vb *viewBridge, footerHovered func() bool) {
	c := ui.Current()
	isActive := ui.NewSelector(a.ActiveTabID)
	isSelectedPath := ui.NewSelector(a.FileTreeSelected)
	isRenaming := ui.NewSelector(a.RenamingPath)
	searching := func() bool { return strings.TrimSpace(a.SearchQuery.Get()) != "" }
	isSelected := func(path string) bool {
		return isSelectedPath.Is(path) || (a.FileTreeSelected.Get() == "" && isActive.Is(path))
	}
	dialogs := newFileTreeDialogs()
	menuOpeners := make(map[string]*ui.Signal[bool])
	clicks := &fileRowClickTracker{}
	blankMenu := fileBlankContextMenu(a)

	ui.OnCleanup(func() {
		vb.fileTree = ui.Element{}
		vb.openFileMenu = nil
		clear(menuOpeners)
	})

	requestDeleteSelected := func() {
		if c.FocusTakesText() || a.RenamingPath.Peek() != "" || dialogs.deleting.Peek().Path != "" {
			return
		}
		if !a.SidebarOpen.Peek() || a.ImmersiveMode.Peek() || a.SidebarMode.Peek() != app.SidebarFiles {
			return
		}
		if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok {
			dialogs.deleting.Set(target)
		}
	}
	restoreFileTreeFocus := func() {
		path := a.FileTreeSelected.Peek()
		if path == "" {
			return
		}
		for _, row := range a.FileRows.Peek() {
			if row.Path == path {
				a.FileTreeFocus.Set(path)
				return
			}
		}
	}
	// macOS 的 Delete 键对应 KeyBackspace，Windows/外接键盘的 Delete 对应 KeyDelete
	ui.Shortcut(ui.Cmd, ui.KeyBackspace, requestDeleteSelected)
	ui.Shortcut(ui.Cmd, ui.KeyDelete, requestDeleteSelected)

	openSelectedMenu := func() {
		if !a.SidebarOpen.Peek() || a.ImmersiveMode.Peek() || a.SidebarMode.Peek() != app.SidebarFiles || a.RenamingPath.Peek() != "" {
			return
		}
		path := a.FileTreeSelected.Peek()
		if path == "" {
			path = a.ActiveTabID.Peek()
		}
		if opener := menuOpeners[path]; opener != nil {
			opener.Set(true)
			return
		}
		rows := a.FileRows.Peek()
		if len(rows) == 0 {
			return
		}
		path = rows[0].Path
		a.FileTreeSelected.Set(path)
		a.FileTreeFocus.Set(path)
		if opener := menuOpeners[path]; opener != nil {
			opener.Set(true)
		}
	}

	vb.openFileMenu = openSelectedMenu
	ui.Column().Ref(&vb.fileTree).OnShortcut(ui.Cmd, ui.KeyN, func() {
		if !c.FocusTakesText() {
			openSelectedMenu()
		}
	}).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Themed(popoverMenuTheme()).Style(
			s.Direction(s.Vertical), s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(s.Transparent),
		).Children(func() {
			// 搜索命中扫描上限时提示
			ui.Show(func() bool { return a.ScanTruncated.Get() && searching() }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(4, 14)).Children(func() {
					ui.Text(l10n.T("文件过多，仅索引前 20,000 项")).Style(
						s.FontSize(11),
						s.TextColor(lightPalette.TextMuted),
					)
				})
			})

			ui.Show(func() bool { return len(a.FileRows.Get()) == 0 }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).PopoverMenu(blankMenu).Children(func() {
					sidebarEmptyNotice(func() string {
						if searching() {
							return l10n.T("无匹配结果")
						}
						return l10n.T("暂无文件")
					})
					ui.Box().Style(s.Grow(1))
				})
			}, func() {
				ui.ScrollView().Style(
					s.Width(s.Fill),
					s.Grow(1),
					s.MinHeight(0),
					s.Padding(6, 10, 16, 12),
				).PopoverMenu(blankMenu).Children(func() {
					ui.ForStore(a.FileRows, func(r workspace.FileTreeRow) string { return r.Path }, func(row *ui.Store[workspace.FileTreeRow]) {
						fileRowView(c, a, row, isSelected, isRenaming, dialogs, menuOpeners, clicks)
					})
				})
			})
		})
		fileFooterView(a, footerHovered, restoreFileTreeFocus)
		ui.Themed(ui.LightTheme()).Style(s.Background(s.Transparent)).Children(func() {
			mountFileTreeDialogs(a, dialogs)
		})
	})
}

func selectedFileTreeTarget(a *app.App, selectedPath string) (fileActionTarget, bool) {
	rows := a.FileRows.Peek()
	for _, candidate := range []string{selectedPath, a.ActiveTabID.Peek()} {
		if candidate == "" {
			continue
		}
		for _, row := range rows {
			if row.Path == candidate {
				return fileActionTarget{Path: row.Path, Name: row.Name, IsDir: row.IsDir}, true
			}
		}
	}
	return fileActionTarget{}, false
}

func fileRowView(c *ui.Context, a *app.App, row *ui.Store[workspace.FileTreeRow], isSelected func(string) bool, isRenaming *ui.Selector[string], dialogs *fileTreeDialogs, menuOpeners map[string]*ui.Signal[bool], clicks *fileRowClickTracker) {
	rowData := row.Peek()
	rowPath := rowData.Path
	expanded := row.Select(func(r *workspace.FileTreeRow) bool { return r.Expanded })
	hasChildren := row.Select(func(r *workspace.FileTreeRow) bool { return r.HasChildren })
	rowMenu := fileRowContextMenu(c, a, rowData, dialogs)
	menuOpen := menuOpeners[rowPath]
	if menuOpen == nil {
		menuOpen = ui.NewSignal(false)
		menuOpeners[rowPath] = menuOpen
	}
	onRowPointer := func(pill *ui.Element) func(ui.PointerEvent) {
		return func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				a.FileTreeSelected.Set(rowPath)
				a.FileTreeFocus.Set(rowPath)
				if ev.Button == 1 {
					menuOpen.Set(true)
					return
				}
			}
			if a.RenamingPath.Peek() == rowPath {
				return
			}
			b := pill.LayoutBounds()
			if ev.X < 0 || ev.Y < 0 || ev.X >= b.W || ev.Y >= b.H {
				return
			}
			if clicks.isDoubleClick(rowPath, ev) {
				a.StartRename(rowPath)
			}
		}
	}
	onRowContextPointer := func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 1 {
			return
		}
		a.FileTreeSelected.Set(rowPath)
		a.FileTreeFocus.Set(rowPath)
		menuOpen.Set(true)
	}
	toggleFolder := func() {
		a.FileTreeSelected.Set(rowPath)
		a.FileTreeFocus.Set(rowPath)
		if a.RenamingPath.Peek() == rowPath {
			return
		}
		a.ToggleDir(rowPath)
		c.Post(func() {
			if a.FileTreeSelected.Peek() == rowPath {
				a.FileTreeFocus.Set(rowPath)
			}
		})
	}
	if rowData.IsDir {
		base := s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(32),
			s.Padding(0, 10, 0, 0),
			s.Align(s.Center),
			s.Radius(lightPalette.PillRadius),
			s.Cursor(s.CursorPointer),
		)
		el := ui.Row().Style(
			s.Width(s.Fill),
			s.Height(fileFolderRowHeight),
			s.Align(s.Center),
			s.Overflow(s.Clip),
			fileTreeFoldStyle,
		).PopoverMenu(func(*ui.Menu) {
			c.Post(func() { menuOpen.Set(true) })
		}).OnPointer(onRowContextPointer)
		ui.Watch(func() bool { return expanded.Get() && hasChildren.Get() }, func(showChildGuide, _ bool) {
			el.Draw(treeGuideDrawer(rowData.Depth, rowData.Guides, rowData.IsLast, showChildGuide, fileGuideSpec, lightPalette.GuideLine))
		})
		el.Children(func() {
			fileRowMenuAnchor(rowMenu, menuOpen, fileFolderRowHeight)
			treeRowIndent(rowData.Depth, fileGuideSpec.indent)
			var pill ui.Element
			ui.Row().Ref(&pill).Role(ui.RoleButton).Label(rowData.Name).Focusable().FocusRing(false).Style(
				s.Dynamic(func() s.Attr {
					return selectablePillStyle(isSelected(rowPath), base)
				}),
			).FocusBind(a.FileTreeFocus, rowPath).OnFocus(func(focused bool) {
				if focused {
					a.FileTreeSelected.Set(rowPath)
				}
			}).OnKey(fileTreeSelectionKey(a, rowPath)).OnPointer(onRowPointer(&pill)).OnClick(func() {
				toggleFolder()
			}).Children(func() {
				ui.Box().Label(func() string {
					if expanded.Get() {
						return l10n.F("收起 %s", rowData.Name)
					}
					return l10n.F("展开 %s", rowData.Name)
				}).Role(ui.RoleButton).Style(
					s.Width(16),
					s.Height(16),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if hasChildren.Peek() {
						toggleFolder()
					}
				}).Children(func() {
					ui.Show(hasChildren, func() {
						ui.Show(expanded, func() {
							ui.Icon(iconChevronDown).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
						}, func() {
							ui.Icon(iconChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
						})
					})
				})
				ui.Box().Style(s.Width(4), s.Height(1), s.NoShrink(true))
				ui.Icon(iconFolder).Style(s.Width(19), s.Height(19), s.TextColor(lightPalette.FolderIcon), s.NoShrink(true))
				ui.Box().Style(s.Width(7), s.Height(1), s.NoShrink(true))
				ui.Show(func() bool { return isRenaming.Is(rowPath) }, func() {
					fileInlineRenameInput(a, rowData)
				}, func() {
					ui.Text(rowData.Name).Style(
						s.FontSize(14),
						s.FontWeight(s.Weight(400)),
						s.TextColor(lightPalette.TextSecondary),
						s.SingleLine(true),
						s.Ellipsis("..."),
						s.Grow(1),
						s.MinWidth(0),
					)
				})
			})
		})
		return
	}

	el := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(fileDocumentRowHeight),
		s.Align(s.Center),
		s.Overflow(s.Clip),
		fileTreeFoldStyle,
	).PopoverMenu(func(*ui.Menu) {
		c.Post(func() { menuOpen.Set(true) })
	}).OnPointer(onRowContextPointer)
	if draw := treeGuideDrawer(rowData.Depth, rowData.Guides, rowData.IsLast, false, fileGuideSpec, lightPalette.GuideLine); draw != nil {
		el.Draw(draw)
	}
	el.Children(func() {
		fileRowMenuAnchor(rowMenu, menuOpen, fileDocumentRowHeight)
		treeRowIndent(rowData.Depth, fileGuideSpec.indent)
		base := s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(34),
			s.Padding(0, 14, 0, 11),
			s.Gap(9),
			s.Align(s.Center),
			s.Radius(lightPalette.PillRadius),
			s.Cursor(s.CursorPointer),
		)
		var pill ui.Element
		ui.Row().Ref(&pill).Role(ui.RoleButton).Label(rowData.Name).Focusable().FocusRing(false).Style(s.Dynamic(func() s.Attr {
			return selectablePillStyle(isSelected(rowPath), base)
		})).FocusBind(a.FileTreeFocus, rowPath).OnFocus(func(focused bool) {
			if focused {
				a.FileTreeSelected.Set(rowPath)
			}
		}).OnKey(fileTreeSelectionKey(a, rowPath)).OnPointer(onRowPointer(&pill)).OnClick(func() {
			a.FileTreeSelected.Set(rowPath)
			a.FileTreeFocus.Set(rowPath)
			if a.RenamingPath.Peek() == rowPath {
				return
			}
			a.OpenFile(rowPath)
		}).Children(func() {
			ui.Icon(iconDoc).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			name := func() {
				ui.Show(func() bool { return isRenaming.Is(rowPath) }, func() {
					fileInlineRenameInput(a, rowData)
				}, func() {
					ui.Text(rowData.Name).Style(s.Dynamic(func() s.Attr {
						return selectableRowTextStyle(isSelected(rowPath))
					}))
				})
			}
			if rowData.SearchDir == "" {
				name()
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				name()
				ui.Text(rowData.SearchDir).Style(
					s.FontSize(11),
					s.TextColor(lightPalette.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("..."),
				)
			})
		})
	})
}

// fileRowMenuAnchor 将行菜单放在对应行下方。
func fileRowMenuAnchor(build func(*ui.Menu), open *ui.Signal[bool], rowHeight float32) {
	ui.Box().Style(
		s.Position(s.Absolute),
		s.Right(0),
		s.Top(0),
		s.Width(1),
		s.Height(1),
		s.Opacity(0),
	).TabStop(false).AccessHidden(true).PopoverMenuButton(build, ui.PopoverMenuButtonOptions{
		Open: open,
		Placement: ui.Placement{
			Side:   ui.SideBottom,
			Align:  s.End,
			Offset: rowHeight + 4,
		},
	})
}

// fileTreeSelectionKey 在可见行之间移动选择。
func fileTreeSelectionKey(a *app.App, current string) func(ui.KeyEvent) bool {
	return func(event ui.KeyEvent) bool {
		if event.Mods != 0 || a.RenamingPath.Peek() != "" {
			return false
		}
		rows := a.FileRows.Peek()
		index := -1
		for i, row := range rows {
			if row.Path == current {
				index = i
				break
			}
		}
		if index < 0 {
			return false
		}
		switch event.Key {
		case ui.KeyUp:
			if index > 0 {
				a.FileTreeSelected.Set(rows[index-1].Path)
				a.FileTreeFocus.Set(rows[index-1].Path)
			}
			return true
		case ui.KeyDown:
			if index+1 < len(rows) {
				a.FileTreeSelected.Set(rows[index+1].Path)
				a.FileTreeFocus.Set(rows[index+1].Path)
			}
			return true
		case ui.KeyRight:
			row := rows[index]
			if row.IsDir && row.HasChildren && !row.Expanded {
				a.ToggleDir(row.Path)
				a.FileTreeFocus.Set(row.Path)
			}
			return true
		case ui.KeyLeft:
			row := rows[index]
			if row.IsDir && row.Expanded {
				a.ToggleDir(row.Path)
				a.FileTreeFocus.Set(row.Path)
			}
			return true
		}
		return false
	}
}
