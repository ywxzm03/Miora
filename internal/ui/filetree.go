package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/workspace"
)

const fileRowDoubleClickWindow = 200 * time.Millisecond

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
	isRenaming := ui.NewSelector(a.RenamingPath)
	searching := func() bool { return strings.TrimSpace(a.SearchQuery.Get()) != "" }
	dialogs := newFileTreeDialogs()
	selected := ui.NewSignal("")
	clicks := &fileRowClickTracker{}
	blankMenu := fileBlankContextMenu(a)

	ui.OnCleanup(func() { vb.fileTree = ui.Element{} })

	requestDeleteSelected := func() {
		if c.FocusTakesText() || a.RenamingPath.Peek() != "" || dialogs.deleting.Peek().Path != "" {
			return
		}
		if !a.SidebarOpen.Peek() || a.ImmersiveMode.Peek() || a.SidebarMode.Peek() != app.SidebarFiles {
			return
		}
		if target, ok := selectedFileTreeTarget(a, selected.Peek()); ok {
			dialogs.deleting.Set(target)
		}
	}
	// macOS 的 Delete 键对应 KeyBackspace，Windows/外接键盘的 Delete 对应 KeyDelete
	ui.Shortcut(ui.Cmd, ui.KeyBackspace, requestDeleteSelected)
	ui.Shortcut(ui.Cmd, ui.KeyDelete, requestDeleteSelected)

	ui.Column().Ref(&vb.fileTree).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Themed(popoverMenuTheme()).Style(
			s.Direction(s.Vertical), s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(s.Transparent),
		).Children(func() {
			// Truncation notice when bounded workspace scan hit the 20k entry cap during search.
			ui.Show(func() bool { return a.ScanTruncated.Get() && searching() }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(4, 14)).Children(func() {
					ui.Text("文件过多，仅索引前 20,000 项").Style(
						s.FontSize(11),
						s.TextColor(lightPalette.TextMuted),
					)
				})
			})

			ui.Show(func() bool { return len(a.FileRows.Get()) == 0 }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).PopoverMenu(blankMenu).Children(func() {
					sidebarEmptyNotice(func() string {
						if searching() {
							return "无匹配结果"
						}
						return "暂无文件"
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
					ui.For(a.FileRows, func(r workspace.FileTreeRow) string { return r.Path }, func(row workspace.FileTreeRow) {
						fileRowView(c, a, row, isActive, isRenaming, dialogs, selected, clicks)
					})
				})
			})
		})
		fileFooterView(a, footerHovered)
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

func fileRowView(c *ui.Context, a *app.App, row workspace.FileTreeRow, isActive, isRenaming *ui.Selector[string], dialogs *fileTreeDialogs, selected *ui.Signal[string], clicks *fileRowClickTracker) {
	rowMenu := fileRowContextMenu(c, a, row, dialogs)
	onRowPointer := func(pill *ui.Element) func(ui.PointerEvent) {
		return func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				selected.Set(row.Path)
			}
			if a.RenamingPath.Peek() == row.Path {
				return
			}
			b := pill.LayoutBounds()
			if ev.X < 0 || ev.Y < 0 || ev.X >= b.W || ev.Y >= b.H {
				return
			}
			if clicks.isDoubleClick(row.Path, ev) {
				a.StartRename(row.Path)
			}
		}
	}
	if row.IsDir {
		el := ui.Row().Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Align(s.Center),
		).PopoverMenu(rowMenu)
		if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, row.Expanded && row.HasChildren, fileGuideSpec, lightPalette.GuideLine); draw != nil {
			el.Draw(draw)
		}
		el.Children(func() {
			treeRowIndent(row.Depth, fileGuideSpec.indent)
			var pill ui.Element
			ui.Row().Ref(&pill).Role(ui.RoleButton).Label(row.Name).Focusable().FocusRing(false).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(32),
				s.Padding(0, 10, 0, 0),
				s.Align(s.Center),
				s.Radius(lightPalette.PillRadius),
				s.Cursor(s.CursorPointer),
				selectionHoverBackground,
			).OnPointer(onRowPointer(&pill)).OnClick(func() {
				selected.Set(row.Path)
				if a.RenamingPath.Peek() == row.Path {
					return
				}
				a.ToggleDir(row.Path)
			}).Children(func() {
				// 16px chevron container centers the chevron directly at railOffset=8 above child guide rails.
				ui.Box().Style(
					s.Width(16),
					s.Height(16),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					if !row.HasChildren {
						return
					}
					if row.Expanded {
						ui.Icon(iconChevronDown).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
					} else {
						ui.Icon(iconChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
					}
				})
				ui.Box().Style(s.Width(4), s.Height(1), s.NoShrink(true))
				ui.Icon(iconFolder).Style(s.Width(19), s.Height(19), s.TextColor(lightPalette.FolderIcon), s.NoShrink(true))
				ui.Box().Style(s.Width(7), s.Height(1), s.NoShrink(true))
				ui.Show(func() bool { return isRenaming.Is(row.Path) }, func() {
					fileInlineRenameInput(a, row)
				}, func() {
					ui.Text(row.Name).Style(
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
		s.Height(38),
		s.Align(s.Center),
	).PopoverMenu(rowMenu)
	if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, false, fileGuideSpec, lightPalette.GuideLine); draw != nil {
		el.Draw(draw)
	}
	el.Children(func() {
		treeRowIndent(row.Depth, fileGuideSpec.indent)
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
		ui.Row().Ref(&pill).Role(ui.RoleButton).Label(row.Name).Focusable().FocusRing(false).Style(s.Dynamic(func() s.Attr {
			return selectablePillStyle(isActive.Is(row.Path), base)
		})).OnPointer(onRowPointer(&pill)).OnClick(func() {
			selected.Set(row.Path)
			if a.RenamingPath.Peek() == row.Path {
				return
			}
			a.OpenFile(row.Path)
		}).Children(func() {
			ui.Icon(iconDoc).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			name := func() {
				ui.Show(func() bool { return isRenaming.Is(row.Path) }, func() {
					fileInlineRenameInput(a, row)
				}, func() {
					ui.Text(row.Name).Style(s.Dynamic(func() s.Attr {
						return selectableRowTextStyle(isActive.Is(row.Path))
					}))
				})
			}
			if row.SearchDir == "" {
				name()
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				name()
				ui.Text(row.SearchDir).Style(
					s.FontSize(11),
					s.TextColor(lightPalette.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("..."),
				)
			})
		})
	})
}
