package ui

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/workspace"
)

const (
	fileRowDoubleClickWindow = 200 * time.Millisecond
	fileFolderRowHeight      = float32(30)
	fileDocumentRowHeight    = float32(30)
	filePillHeight           = float32(28)
	fileSectionDividerHeight = float32(28)
)

var (
	fileTreeFoldTransition = &ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
	}

	fileTreeFoldStyle = s.Of(
		ui.Animate(fileTreeFoldTransition),
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	)

	fileTreeSelectionPillTransition = &ui.Transition{
		Position:  true,
		Width:     true,
		Colors:    true,
		Opacity:   true,
		Animation: ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut},
	}

	fileTreeRowColorTransition = ui.Animate(&ui.Transition{
		Colors:    true,
		Animation: ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut},
	})

	fileTreeScrollMotion = ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
)

var fileDocumentPillStyle = s.Of(
	s.Grow(1),
	s.MinWidth(0),
	s.Height(filePillHeight),
	s.Padding(0, 6, 0, 9),
	s.Gap(7),
	s.Align(s.Center),
	s.Radius(appPalette.RowRadius),
	s.Cursor(s.CursorPointer),
)

func fileTreePillStyle(selected bool, base s.Attr) s.Attr {
	if selected {
		return s.Of(
			base,
			fileTreeRowColorTransition,
			s.Background(s.Transparent),
			s.TextColor(appPalette.TextPrimary),
			s.Pressed(s.Background(appPalette.PressedBg.Alpha(0.45))),
		)
	}
	return s.Of(
		base,
		fileTreeRowColorTransition,
		s.Background(s.Transparent),
		s.TextColor(appPalette.SidebarText),
		s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
		s.Pressed(s.Background(appPalette.PressedBg), s.TextColor(appPalette.TextPrimary)),
	)
}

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

	requestDeleteSelected := func() {
		if c.FocusTakesText() || a.RenamingPath.Peek() != "" || dialogs.deleting.Peek().Path != "" {
			return
		}
		if !a.SidebarOpen.Peek() || a.ImmersiveMode.Peek() || a.SidebarMode.Peek() != app.SidebarFiles {
			return
		}
		if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok {
			if target.Missing {
				a.RemoveNoteRoot(target.Path)
				return
			}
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
				a.FileTreeFocus.Set(row.Key())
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
		rows := a.FileRows.Peek()
		if len(rows) == 0 {
			return
		}
		path := a.FileTreeSelected.Peek()
		if path == "" {
			path = a.ActiveTabID.Peek()
		}
		for _, row := range rows {
			if row.Path == path {
				if opener := menuOpeners[row.Key()]; opener != nil {
					opener.Set(true)
					return
				}
			}
		}
		first := rows[0]
		a.FileTreeSelected.Set(first.Path)
		a.FileTreeFocus.Set(first.Key())
		if opener := menuOpeners[first.Key()]; opener != nil {
			opener.Set(true)
		}
	}

	treeCol := ui.Column()
	treeGen := vb.bindFileTree(treeCol, openSelectedMenu, func() bool {
		return dialogs.deleting.Peek().Path != ""
	})
	ui.OnCleanup(func() {
		vb.clearFileTree(treeGen)
		clear(menuOpeners)
	})
	treeCol.OnShortcut(ui.Cmd, ui.KeyN, func() {
		if !c.FocusTakesText() {
			openSelectedMenu()
		}
	}).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Grow(1), s.MinHeight(0),
			s.Background(s.Transparent),
		).PopoverMenu(blankMenu).Children(func() {
			ui.Show(func() bool { return a.ScanTruncated.Get() && searching() }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(4, 14)).Children(func() {
					ui.Text(l10n.T("文件过多，仅索引前 20,000 项")).Style(
						s.FontSize(11),
						s.TextColor(appPalette.TextMuted),
					)
				})
			})

			ui.Show(func() bool { return len(a.FileRows.Get()) == 0 }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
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
					s.Padding(4, 8, 14, 10),
				).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						fileSelectionPill(a, searching, dialogs)
						ui.Show(searching, func() {
							ui.ForStore(a.FileRows, func(r workspace.FileTreeRow) string { return r.Key() }, func(row *ui.Store[workspace.FileTreeRow]) {
								fileRowView(c, a, row, isSelected, isRenaming, dialogs, menuOpeners, clicks)
							})
						}, func() {
							ui.ForStore(a.NoteRows, func(r workspace.FileTreeRow) string { return r.Key() }, func(row *ui.Store[workspace.FileTreeRow]) {
								fileRowView(c, a, row, isSelected, isRenaming, dialogs, menuOpeners, clicks)
							})
							ui.Show(func() bool { return len(a.NoteRows.Get()) > 0 && len(a.TempRows.Get()) > 0 }, func() {
								tempSectionDivider(a)
							})
							ui.ForStore(a.TempRows, func(r workspace.FileTreeRow) string { return r.Key() }, func(row *ui.Store[workspace.FileTreeRow]) {
								fileRowView(c, a, row, isSelected, isRenaming, dialogs, menuOpeners, clicks)
							})
						})
					})
				})
			})
		})
		fileFooterView(a, footerHovered, restoreFileTreeFocus)
		mountFileTreeDialogs(a, dialogs)
	})
}

// fileSelectionPill 在文件树背后用同一个胶囊平滑跟随当前选中项，并在删除确认时提示目标行。
func fileSelectionPill(a *app.App, searching func() bool, dialogs *fileTreeDialogs) {
	type selectionPos struct {
		top      float32
		depth    int
		found    bool
		missing  bool
		deleting bool
	}
	pillOffset := (fileDocumentRowHeight - filePillHeight) / 2
	pos := ui.NewMemo(func() selectionPos {
		selectedPath := a.FileTreeSelected.Get()
		if selectedPath == "" {
			selectedPath = a.ActiveTabID.Get()
		}
		if selectedPath == "" {
			return selectionPos{}
		}
		deletingPath := dialogs.deleting.Get().Path
		if searching() {
			for i, row := range a.FileRows.Get() {
				if row.Path == selectedPath {
					return selectionPos{
						top:      float32(i)*fileDocumentRowHeight + pillOffset,
						depth:    row.Depth,
						found:    true,
						missing:  row.Missing,
						deleting: deletingPath != "" && deletingPath == row.Path,
					}
				}
			}
			return selectionPos{}
		}
		notes := a.NoteRows.Get()
		for i, row := range notes {
			if row.Path == selectedPath {
				return selectionPos{
					top:      float32(i)*fileDocumentRowHeight + pillOffset,
					depth:    row.Depth,
					found:    true,
					missing:  row.Missing,
					deleting: deletingPath != "" && deletingPath == row.Path,
				}
			}
		}
		temps := a.TempRows.Get()
		baseY := float32(len(notes)) * fileDocumentRowHeight
		if len(notes) > 0 && len(temps) > 0 {
			baseY += fileSectionDividerHeight
		}
		for i, row := range temps {
			if row.Path == selectedPath {
				return selectionPos{
					top:      baseY + float32(i)*fileDocumentRowHeight + pillOffset,
					depth:    row.Depth,
					found:    true,
					missing:  row.Missing,
					deleting: deletingPath != "" && deletingPath == row.Path,
				}
			}
		}
		return selectionPos{}
	})

	ui.Show(func() bool { return pos.Get().found }, func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(func() float32 { return pos.Get().top }),
			s.Left(func() float32 { return float32(pos.Get().depth) * fileGuideSpec.indent }),
			s.Right(0),
			s.Height(filePillHeight),
			s.Radius(appPalette.RowRadius),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.Dynamic(func() s.Attr {
				p := pos.Get()
				bg := appPalette.SelectionBg
				border := s.Transparent
				if p.deleting {
					bg = appPalette.DangerBg
					border = appPalette.DangerBorder
				}
				opacity := float32(1)
				if p.missing {
					opacity = 0.55
				}
				return s.Of(s.Background(bg), s.BorderColor(border), s.Opacity(opacity))
			}),
			ui.Animate(fileTreeSelectionPillTransition),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
		)
	})
}

// tempSectionDivider 在笔记区与临时区并存时渲染极简分割线与临时区提示。
func tempSectionDivider(a *app.App) {
	hovered := ui.NewSignal(false)
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(fileSectionDividerHeight),
		s.Padding(8, 4, 2, 4),
		s.Gap(6),
		s.Align(s.Center),
	).OnHover(hovered.Set).Children(func() {
		ui.Row().Label(l10n.T("临时打开 · 重启后清空")).Tooltip(l10n.T("临时打开 · 重启后清空")).Style(
			s.Align(s.Center), s.NoShrink(true),
		).Children(func() {
			ui.Icon(icons.Hourglass).Style(s.Width(11), s.Height(11), s.TextColor(appPalette.TextMuted))
		})
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(appPalette.Hairline))
		ui.Show(hovered, func() {
			ui.Box().Role(ui.RoleButton).Label(l10n.T("清空临时打开")).Tooltip(l10n.T("清空临时打开")).Style(
				s.Width(18), s.Height(18), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
				s.NoShrink(true), s.Cursor(s.CursorPointer), s.TextColor(appPalette.TextMuted),
				s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
				s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.92)),
				hoverRevealMotion,
			).OnClick(a.ClearTempRoots).Children(func() {
				ui.Icon(icons.Close).Style(s.Width(10), s.Height(10))
			})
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
			if row.Path == candidate && !row.IsDraft {
				return fileActionTarget{
					Path:    row.Path,
					Name:    row.Name,
					IsDir:   row.IsDir,
					IsRoot:  row.IsRoot,
					Missing: row.Missing,
					Section: row.Section,
				}, true
			}
		}
	}
	return fileActionTarget{}, false
}

func fileRowActions(a *app.App, rowData workspace.FileTreeRow, hovered *ui.Signal[bool], isRenaming *ui.Selector[string]) {
	if rowData.SearchHit {
		return
	}
	rowPath := rowData.Path
	showActions := func() bool { return hovered.Get() && !isRenaming.Is(rowPath) }
	if rowData.Section == workspace.SectionNotes {
		if rowData.IsRoot && rowData.IsDir {
			ui.Show(showActions, func() {
				fileRowActionButton(l10n.F("从笔记移除 %s", rowData.Name), l10n.T("从笔记移除"), icons.Close, 11, func() {
					a.RemoveNoteRoot(rowPath)
				})
			})
		}
		return
	}

	canImport := func() bool {
		_ = a.NoteRows.Get()
		return !a.IsNotePath(rowPath)
	}
	ui.Show(func() bool {
		return showActions() && (rowData.IsRoot || canImport())
	}, func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.NoShrink(true)).Children(func() {
			ui.Show(canImport, func() {
				fileRowActionButton(l10n.F("导入到笔记 %s", rowData.Name), l10n.T("导入到笔记"), icons.Plus, 12, func() {
					a.ImportPath(rowPath)
				})
			})

			if rowData.IsRoot {
				fileRowActionButton(l10n.F("从临时打开移除 %s", rowData.Name), l10n.T("从列表移除"), icons.Close, 11, func() {
					a.RemoveTempRoot(rowPath)
				})
			}
		})
	})
}

func fileRowActionButton(label, tip string, icon *ui.SVG, iconSize float32, onClick func()) {
	ui.Box().Role(ui.RoleButton).Label(label).Tooltip(tip).Style(
		s.Width(20), s.Height(20), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
		s.NoShrink(true), s.Cursor(s.CursorPointer), s.TextColor(appPalette.TextMuted),
		s.Hover(s.Background(appPalette.SelectionBg), s.TextColor(appPalette.TextPrimary)),
		s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.92)),
		hoverRevealMotion,
	).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize))
	})
}

func fileRowView(c *ui.Context, a *app.App, row *ui.Store[workspace.FileTreeRow], isSelected func(string) bool, isRenaming *ui.Selector[string], dialogs *fileTreeDialogs, menuOpeners map[string]*ui.Signal[bool], clicks *fileRowClickTracker) {
	rowData := row.Peek()
	if rowData.IsDraft {
		el := fileDocumentRow(row)
		el.ScrollIntoView(ui.ScrollIntoViewOptions{
			Animation:        &fileTreeScrollMotion,
			NearestContainer: true,
		})
		el.Children(func() {
			treeRowIndent(rowData.Depth, fileGuideSpec.indent)
			ui.Row().Style(fileDocumentPillStyle, s.TextColor(appPalette.TextPrimary)).Children(func() {
				fileDocumentIcon(rowData.Section)
				fileInlineRenameInput(a, rowData)
			})
		})
		return
	}
	rowPath := rowData.Path
	rowKey := rowData.Key()
	expanded := row.Select(func(r *workspace.FileTreeRow) bool { return r.Expanded })
	hasChildren := row.Select(func(r *workspace.FileTreeRow) bool { return r.HasChildren })
	missing := row.Select(func(r *workspace.FileTreeRow) bool { return r.Missing })
	rowMenu := fileRowContextMenu(c, a, rowData, dialogs)
	menuOpen := menuOpeners[rowKey]
	if menuOpen == nil {
		menuOpen = ui.NewSignal(false)
		menuOpeners[rowKey] = menuOpen
	}
	onRowPointer := func(pill *ui.Element) func(ui.PointerEvent) {
		return func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				a.FileTreeSelected.Set(rowPath)
				a.FileTreeFocus.Set(rowKey)
				if ev.Button == 1 {
					menuOpen.Set(true)
					return
				}
			}
			if missing.Peek() || a.RenamingPath.Peek() == rowPath {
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
		a.FileTreeFocus.Set(rowKey)
		menuOpen.Set(true)
	}
	toggleFolder := func() {
		a.FileTreeSelected.Set(rowPath)
		a.FileTreeFocus.Set(rowKey)
		if missing.Peek() {
			a.NotifyStatus(l10n.F("原路径已失效：%s", rowPath))
			return
		}
		if a.RenamingPath.Peek() == rowPath {
			return
		}
		a.ToggleDir(rowData.Section, rowPath)
		c.Post(func() {
			if a.FileTreeSelected.Peek() == rowPath {
				a.FileTreeFocus.Set(rowKey)
			}
		})
	}

	if rowData.IsDir {
		rowHovered := ui.NewSignal(false)
		base := s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(filePillHeight),
			s.Padding(0, 6, 0, 2),
			s.Align(s.Center),
			s.Radius(appPalette.RowRadius),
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
		drawFileTreeGuides(el, row)
		revealSelectedRow(el, func() bool { return isSelected(rowPath) })
		el.Children(func() {
			fileRowMenuAnchor(rowMenu, menuOpen, fileFolderRowHeight)
			treeRowIndent(rowData.Depth, fileGuideSpec.indent)
			var pill ui.Element
			pillEl := ui.Row().Ref(&pill).Role(ui.RoleButton).Label(rowData.Name).AccessSelected(func() bool {
				return isSelected(rowPath)
			}).Focusable().FocusRing(false).Style(
				s.Dynamic(func() s.Attr {
					st := fileTreePillStyle(isSelected(rowPath), base)
					if missing.Get() {
						st = s.Of(st, s.Opacity(0.48))
					}
					return st
				}),
			).FocusBind(a.FileTreeFocus, rowKey).OnHover(rowHovered.Set).OnFocus(func(focused bool) {
				if focused {
					a.FileTreeSelected.Set(rowPath)
				}
			}).OnKey(fileTreeSelectionKey(a, rowKey)).OnPointer(onRowPointer(&pill)).OnClick(func() {
				toggleFolder()
			})
			if rowData.Missing {
				pillEl.Tooltip(l10n.T("原路径已失效"))
			}
			pillEl.Children(func() {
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
						ui.Icon(icons.ChevronRight).Style(
							s.Width(13),
							s.Height(13),
							s.TextColor(appPalette.Chevron),
							ui.Animate(disclosureChevronTransition),
							s.Rotate(func() float32 {
								if expanded.Get() {
									return 90
								}
								return 0
							}),
						)
					})
				})
				ui.Box().Style(s.Width(3), s.Height(1), s.NoShrink(true))
				if rowData.Section == workspace.SectionTemp {
					ui.Icon(icons.FolderOutline).Style(s.Width(16), s.Height(16), s.TextColor(appPalette.RowSubtitle), s.NoShrink(true))
				} else {
					ui.Icon(icons.Folder).Style(s.Width(16), s.Height(16), s.TextColor(appPalette.FolderIcon), s.NoShrink(true))
				}
				ui.Box().Style(s.Width(6), s.Height(1), s.NoShrink(true))
				ui.Show(func() bool { return isRenaming.Is(rowPath) }, func() {
					fileInlineRenameInput(a, rowData)
				}, func() {
					ui.Text(rowData.Name).Style(s.Dynamic(func() s.Attr {
						return selectableRowTextStyle(isSelected(rowPath))
					}))
				})
				fileRowActions(a, rowData, rowHovered, isRenaming)
			})
		})
		return
	}

	rowHovered := ui.NewSignal(false)
	el := fileDocumentRow(row).PopoverMenu(func(*ui.Menu) {
		c.Post(func() { menuOpen.Set(true) })
	}).OnPointer(onRowContextPointer)
	revealSelectedRow(el, func() bool { return isSelected(rowPath) })
	el.Children(func() {
		fileRowMenuAnchor(rowMenu, menuOpen, fileDocumentRowHeight)
		treeRowIndent(rowData.Depth, fileGuideSpec.indent)
		var pill ui.Element
		pillEl := ui.Row().Ref(&pill).Role(ui.RoleButton).Label(rowData.Name).AccessSelected(func() bool {
			return isSelected(rowPath)
		}).Focusable().FocusRing(false).Style(s.Dynamic(func() s.Attr {
			st := fileTreePillStyle(isSelected(rowPath), fileDocumentPillStyle)
			if missing.Get() {
				st = s.Of(st, s.Opacity(0.48))
			}
			return st
		})).FocusBind(a.FileTreeFocus, rowKey).OnHover(rowHovered.Set).OnFocus(func(focused bool) {
			if focused {
				a.FileTreeSelected.Set(rowPath)
			}
		}).OnKey(fileTreeSelectionKey(a, rowKey)).OnPointer(onRowPointer(&pill)).OnClick(func() {
			a.FileTreeSelected.Set(rowPath)
			a.FileTreeFocus.Set(rowKey)
			if missing.Peek() {
				a.NotifyStatus(l10n.F("原路径已失效：%s", rowPath))
				return
			}
			if a.RenamingPath.Peek() == rowPath {
				return
			}
			a.OpenFile(rowPath)
		})
		if rowData.Missing {
			pillEl.Tooltip(l10n.T("原路径已失效"))
		}
		pillEl.Children(func() {
			fileDocumentIcon(rowData.Section)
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
			} else {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					name()
					ui.Text(rowData.SearchDir).Style(
						s.FontSize(11),
						s.TextColor(appPalette.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("..."),
					)
				})
			}
			fileRowActions(a, rowData, rowHovered, isRenaming)
		})
	})
}

func fileDocumentRow(row *ui.Store[workspace.FileTreeRow]) ui.Element {
	el := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(fileDocumentRowHeight),
		s.Align(s.Center),
		s.Overflow(s.Clip),
		fileTreeFoldStyle,
	)
	drawFileTreeGuides(el, row)
	return el
}

func revealSelectedRow(el ui.Element, selected func() bool) {
	ui.Watch(selected, func(on, prev bool) {
		if on && !prev {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{
				Animation:        &fileTreeScrollMotion,
				NearestContainer: true,
			})
		}
	})
}

func fileDocumentIcon(section workspace.Section) {
	st := s.Of(s.Width(15), s.Height(15), s.NoShrink(true))
	if section == workspace.SectionTemp {
		st = s.Of(st, s.TextColor(appPalette.RowSubtitle))
	}
	ui.Icon(icons.Doc).Style(st)
}

// drawFileTreeGuides 跟随保留行的分支变化，重新绘制删除后的末尾引导线
func drawFileTreeGuides(el ui.Element, row *ui.Store[workspace.FileTreeRow]) {
	ui.WatchFunc(row.Get, func(r, _ workspace.FileTreeRow) {
		el.Draw(treeGuideDrawer(r.Depth, r.Guides, r.IsLast, r.Expanded && r.HasChildren, fileGuideSpec, appPalette.GuideLine))
	}, func(a, b workspace.FileTreeRow) bool {
		return a.Depth == b.Depth && a.IsLast == b.IsLast && (a.Expanded && a.HasChildren) == (b.Expanded && b.HasChildren) &&
			slices.Equal(a.Guides, b.Guides)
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
func fileTreeSelectionKey(a *app.App, currentKey string) func(ui.KeyEvent) bool {
	return func(event ui.KeyEvent) bool {
		if event.Mods != 0 || a.RenamingPath.Peek() != "" {
			return false
		}
		rows := a.FileRows.Peek()
		index := -1
		for i, row := range rows {
			if row.Key() == currentKey {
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
				a.FileTreeFocus.Set(rows[index-1].Key())
			}
			return true
		case ui.KeyDown:
			if index+1 < len(rows) {
				a.FileTreeSelected.Set(rows[index+1].Path)
				a.FileTreeFocus.Set(rows[index+1].Key())
			}
			return true
		case ui.KeyRight:
			row := rows[index]
			if row.IsDir && row.HasChildren && !row.Expanded && !row.Missing {
				a.ToggleDir(row.Section, row.Path)
				a.FileTreeFocus.Set(row.Key())
			}
			return true
		case ui.KeyLeft:
			row := rows[index]
			if row.IsDir && row.Expanded && !row.Missing {
				a.ToggleDir(row.Section, row.Path)
				a.FileTreeFocus.Set(row.Key())
			}
			return true
		}
		return false
	}
}
