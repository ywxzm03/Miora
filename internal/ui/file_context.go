package ui

import (
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/workspace"
)

var (
	inlineInputFocusBorder = ld("#3B82F6", "#60A5FA")
	inlineInputFocusGlow   = s.LightDark(s.RGBA(59, 130, 246, 0.16), s.RGBA(96, 165, 250, 0.22))
	inlineInputDangerGlow  = s.LightDark(s.RGBA(220, 38, 38, 0.16), s.RGBA(255, 100, 103, 0.24))

	inlineInputTransition = &ui.Transition{
		Colors:    true,
		Shadow:    true,
		Opacity:   true,
		Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut},
	}

	inlineErrorShakeFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 40 * time.Millisecond, Value: -3.5, Ease: ui.EaseOut},
		{At: 90 * time.Millisecond, Value: 3, Ease: ui.EaseInOut},
		{At: 140 * time.Millisecond, Value: -2, Ease: ui.EaseInOut},
		{At: 190 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		{At: 230 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
	}

	deleteDialogMotion = s.Of(
		ui.Animate(&ui.Transition{
			Opacity:      true,
			Pose:         true,
			Animation:    ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: 120 * time.Millisecond,
			ExitEase:     ui.EaseOut,
		}),
		s.Enter(s.Opacity(0), s.Scale(0.96), s.Translate(0, 4)),
		s.Exit(s.Opacity(0), s.Scale(0.97), s.Translate(0, 2)),
	)

	dialogButtonMotion = ui.Animate(&ui.Transition{
		Colors:    true,
		Pose:      true,
		Animation: ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut},
	})
)

type fileActionTarget struct {
	Path    string
	Name    string
	IsDir   bool
	IsRoot  bool
	Missing bool
	Section workspace.Section
}

type fileTreeDialogs struct {
	deleting     *ui.Signal[fileActionTarget]
	deletingBusy *ui.Signal[bool]
}

func newFileTreeDialogs() *fileTreeDialogs {
	return &fileTreeDialogs{
		deleting:     ui.NewSignal(fileActionTarget{}),
		deletingBusy: ui.NewSignal(false),
	}
}

func mountFileTreeDialogs(a *app.App, d *fileTreeDialogs) {
	ui.Watch(d.deleting.Get, func(cur, prev fileActionTarget) {
		if prev.Path != "" && cur.Path == "" && d.deletingBusy.Peek() {
			d.deleting.Set(prev)
		}
	})
	ui.DialogFor(d.deleting, func(target fileActionTarget, panel ui.Element) {
		workspaceDeleteDialog(a, d, target, panel)
	})
}

func fileImportAndCreateMenuItems(m *ui.Menu, a *app.App) {
	m.Item(l10n.T("导入文件夹…")).OnClick(a.ImportFolderDialog)
	m.Item(l10n.T("导入文件…")).OnClick(a.ImportFilesDialog)
	m.Separator()
	m.Item(l10n.T(createFolder)).OnClick(func() {
		a.CreateItemWithDialog(true)
	})
	m.Item(l10n.T(createFile)).OnClick(func() {
		a.CreateItemWithDialog(false)
	})
}

func fileBlankContextMenu(a *app.App) func(*ui.Menu) {
	return func(m *ui.Menu) {
		stylePopoverMenu(m)
		fileImportAndCreateMenuItems(m, a)
	}
}

func fileRowContextMenu(c *ui.Context, a *app.App, row workspace.FileTreeRow, d *fileTreeDialogs) func(*ui.Menu) {
	return func(m *ui.Menu) {
		stylePopoverMenu(m)
		if row.Missing {
			m.Item(l10n.T("从笔记移除")).OnClick(func() { a.RemoveNoteRoot(row.Path) })
			return
		}

		target := fileActionTarget{
			Path:    row.Path,
			Name:    row.Name,
			IsDir:   row.IsDir,
			IsRoot:  row.IsRoot,
			Section: row.Section,
		}

		hasMountActions := false
		if row.Section == workspace.SectionTemp && !a.IsNotePath(row.Path) {
			m.Item(l10n.T("导入到笔记")).OnClick(func() { a.ImportPath(row.Path) })
			hasMountActions = true
		}
		if row.IsRoot {
			if row.Section == workspace.SectionNotes {
				m.Item(l10n.T("从笔记移除")).OnClick(func() { a.RemoveNoteRoot(row.Path) })
			} else {
				m.Item(l10n.T("从列表移除")).OnClick(func() { a.RemoveTempRoot(row.Path) })
			}
			hasMountActions = true
		}
		if hasMountActions {
			m.Separator()
		}

		if baseDir := fileCreateBaseDir(row); baseDir != "" {
			fileCreateMenuItems(m, a, baseDir)
		}
		m.Item(l10n.T("重命名")).OnClick(func() { a.StartRename(row.Path) })
		m.Separator()

		relative := ""
		if root, rootIsDir, _, ok := a.RootForPath(row.Path); ok && rootIsDir {
			relative = relativeWorkspacePath(root, row.Path)
		}
		m.Item(l10n.T("复制路径")).Shortcut(ui.Cmd|ui.Shift, ui.KeyC).OnClick(func() { c.WriteClipboard(row.Path) })
		m.Item(l10n.T("复制相对路径")).Disabled(relative == "").OnClick(func() { c.WriteClipboard(relative) })
		m.Separator()

		m.Item(a.FileManagerActionLabel()).OnClick(func() {
			if err := a.RevealInFileManager(row.Path, row.IsDir); err != nil {
				a.NotifyStatus(l10n.F("打开位置失败：%s", err.Error()))
			}
		})

		m.Separator()
		m.Item(l10n.T("删除")).Danger().OnClick(func() { d.deleting.Set(target) })
	}
}

func fileCreateMenuItems(m *ui.Menu, a *app.App, baseDir string) {
	m.Item(l10n.T(createFile)).OnClick(func() {
		a.CreateUntitledItemIn(baseDir, false)
	})
	m.Item(l10n.T(createFolder)).OnClick(func() {
		a.CreateUntitledItemIn(baseDir, true)
	})
}

func createFileFromShortcut(a *app.App, treeFocused bool) {
	if treeFocused {
		for _, row := range a.FileRows.Peek() {
			if row.Path == a.FileTreeSelected.Peek() && !row.Missing && !row.IsDraft {
				a.CreateUntitledItemIn(fileCreateBaseDir(row), false)
				return
			}
		}
	}
	if tab := a.ActiveTab(); tab != nil && tab.Path != "" {
		a.CreateUntitledItemIn(filepath.Dir(tab.Path), false)
		return
	}
	a.CreateItemWithDialog(false)
}

func fileCreateBaseDir(row workspace.FileTreeRow) string {
	if row.IsDir {
		return row.Path
	}
	if row.IsRoot {
		return ""
	}
	return filepath.Dir(row.Path)
}

// fileInlineRenameInput 在文件树当前行内原地编辑文件或文件夹名称
func fileInlineRenameInput(a *app.App, row workspace.FileTreeRow) {
	draft := ui.NewSignal(row.Name)
	invalid := ui.NewSignal(false)
	shakeX := ui.NewAnimated(0, ui.Animation{})
	submitting := false
	lastErrorSeq := a.RenameErrorSeq.Peek()

	ui.Watch(a.RenameErrorSeq.Get, func(seq, _ uint64) {
		if seq == 0 || seq == lastErrorSeq {
			return
		}
		lastErrorSeq = seq
		submitting = false
		invalid.Set(true)
		shakeX.Play(inlineErrorShakeFrames)
	})

	cancel := func() {
		if row.IsDraft {
			a.CancelFileDraft(row.Path)
			return
		}
		if submitting {
			return
		}
		a.CancelRename(row.Path)
	}
	commit := func() {
		if row.IsDraft {
			a.CommitFileDraft(row.Path, draft.Peek())
			return
		}
		if submitting {
			return
		}
		next := strings.TrimSpace(draft.Peek())
		if next == "" || next == row.Name {
			a.CancelRename(row.Path)
			return
		}
		submitting = true
		a.RenameWorkspaceItem(row.Path, next, row.IsDir)
	}

	in := ui.TextInputBase(draft).
		OnChange(func() { invalid.Set(false) }).
		OnSubmit(commit).
		OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEscape:
				cancel()
				return true
			case ui.KeyTab:
				if row.IsDraft {
					cancel()
				} else {
					commit()
				}
				return true
			}
			return false
		})
	in.Label(l10n.T("重命名")).Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(22),
		s.Padding(0, 6),
		s.Radius(5),
		s.Overflow(s.Clip),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.FontSize(interfaceFontSize),
		s.FontWeight(s.Weight(400)),
		s.TextColor(appPalette.TextPrimary),
		s.CaretColor(appPalette.TextPrimary),
		s.Dynamic(func() s.Attr {
			if invalid.Get() {
				return s.Of(
					s.BorderColor(appPalette.DangerText),
					s.Shadow(s.BoxShadow{Spread: 2, Color: inlineInputDangerGlow}),
				)
			}
			return s.Of(
				s.BorderColor(inlineInputFocusBorder),
				s.Shadow(s.BoxShadow{Spread: 2, Color: inlineInputFocusGlow}),
			)
		}),
		ui.Animate(inlineInputTransition),
		s.Enter(s.Opacity(0)),
		ui.LivePose(ui.AnimatedPose{X: shakeX}),
	)
	if row.IsDraft {
		in.OnPressOutside(cancel)
	} else {
		in.OnPressOutside(func() {
			if invalid.Peek() {
				cancel()
				return
			}
			commit()
		})
	}
	in.Focus()
	in.SetTextSelection(0, renameSelectionEnd(row.Name, row.IsDir))
}

func renameSelectionEnd(name string, isDir bool) int {
	if !isDir {
		if ext := filepath.Ext(name); ext != "" {
			if stem := strings.TrimSuffix(name, ext); stem != "" {
				return utf8.RuneCountInString(stem)
			}
		}
	}
	return utf8.RuneCountInString(name)
}

func relativeWorkspacePath(root, target string) string {
	if root == "" || target == "" {
		return ""
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return ""
	}
	return rel
}

func workspaceDeleteDialog(a *app.App, d *fileTreeDialogs, target fileActionTarget, panel ui.Element) {
	failure := ui.NewSignal("")
	busy := d.deletingBusy
	closed := false
	ui.OnCleanup(func() { closed = true })

	title := l10n.T("删除文件")
	message := l10n.T("此操作将永久删除磁盘上的文件，且无法撤销。")
	if target.IsDir {
		title = l10n.T("删除文件夹")
		message = l10n.T("此操作将永久删除该文件夹及其全部内容，且无法撤销。")
	}

	subtitle := ""
	if root, rootIsDir, _, ok := a.RootForPath(target.Path); ok && rootIsDir {
		if rel := relativeWorkspacePath(root, target.Path); rel != "" && rel != "." && rel != target.Name {
			subtitle = rel
		}
	}

	confirm := func() {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		failure.Set("")
		a.DeleteWorkspaceItem(target.Path, target.IsDir, func(err error) {
			busy.Set(false)
			if closed {
				return
			}
			if err != nil {
				failure.Set(l10n.F("删除失败：%s", err.Error()))
				return
			}
			d.deleting.Set(fileActionTarget{})
		})
	}

	cardBg := ld("#F5F5F7", "#2F2F2F")
	panel.Label(title).Style(
		s.Width(372),
		s.Padding(20, 22, 18, 22),
		s.Gap(12),
		s.Radius(14),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.PopoverBorder),
		popoverElevation(),
		deleteDialogMotion,
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(15.5),
				s.FontWeight(s.Semibold),
				s.TextColor(appPalette.TextPrimary),
			)
			ui.Text(message).Style(
				s.FontSize(interfaceFontSize),
				s.LineHeight(1.5),
				s.TextColor(appPalette.TextSecondary),
			)
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(9),
			s.Padding(9, 11),
			s.Radius(appPalette.CardRadius),
			s.Background(cardBg),
		).Children(func() {
			if target.IsDir {
				icon := icons.Folder
				iconColor := appPalette.FolderIcon
				if target.Section == workspace.SectionTemp {
					icon = icons.FolderOutline
					iconColor = appPalette.TextMuted
				}
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(iconColor), s.NoShrink(true))
			} else {
				ui.Icon(icons.Doc).Style(s.Width(15), s.Height(15), s.TextColor(appPalette.TextMuted), s.NoShrink(true))
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(target.Name).Style(
					s.FontSize(interfaceFontSize),
					s.FontWeight(s.Weight(500)),
					s.TextColor(appPalette.TextPrimary),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				if subtitle != "" {
					ui.Text(subtitle).Style(
						s.FontSize(11.5),
						s.TextColor(appPalette.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				}
			})
		})

		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure).Style(s.TextColor(appPalette.DangerText), s.FontSize(12))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.MarginTop(4)).Children(func() {
			ui.Button(l10n.T("取消")).Disabled(busy).Style(
				s.Padding(6, 14),
				s.Radius(appPalette.CardRadius),
				s.Background(appPalette.ControlBg),
				s.BorderWidth(1),
				s.BorderColor(appPalette.ButtonBorder),
				s.FontSize(interfaceFontSize),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextPrimary),
				s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
				s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.97)),
				dialogButtonMotion,
			).OnClick(func() { d.deleting.Set(fileActionTarget{}) })
			ui.Button(func() string {
				if busy.Get() {
					return l10n.T("删除中…")
				}
				return l10n.T("确认删除")
			}).Disabled(busy).Style(
				s.Padding(6, 14),
				s.Radius(appPalette.CardRadius),
				s.Background(ld("#DC2626", "#E0484B")),
				s.BorderWidth(0),
				s.FontSize(interfaceFontSize),
				s.FontWeight(s.Weight(500)),
				s.TextColor(s.RGB(255, 255, 255)),
				s.Hover(s.Background(ld("#B91C1C", "#C83B3E"))),
				s.Pressed(s.Background(ld("#991B1B", "#B03033")), s.Scale(0.97)),
				dialogButtonMotion,
			).OnClick(confirm).Focus()
		})
	})
}
