package ui

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/platform"
	"github.com/ywxzm03/Miora/internal/workspace"
)

var openInFileManager = platform.OpenInFileManager

type fileActionTarget struct {
	Path    string
	Name    string
	IsDir   bool
	IsRoot  bool
	Missing bool
	Section workspace.Section
}

type fileTreeDialogs struct {
	deleting *ui.Signal[fileActionTarget]
}

func newFileTreeDialogs() *fileTreeDialogs {
	return &fileTreeDialogs{
		deleting: ui.NewSignal(fileActionTarget{}),
	}
}

func mountFileTreeDialogs(a *app.App, d *fileTreeDialogs) {
	ui.DialogFor(d.deleting, func(target fileActionTarget, panel ui.Element) {
		workspaceDeleteDialog(a, d.deleting, target, panel)
	})
}

func fileImportAndCreateMenuItems(m *ui.Menu, a *app.App, baseDir string) {
	m.Item(l10n.T("导入文件夹…")).OnClick(a.ImportFolderDialog)
	m.Item(l10n.T("导入文件…")).OnClick(a.ImportFilesDialog)
	m.Separator()
	m.Item(l10n.T(createFolder)).OnClick(func() {
		a.CreateUntitledItemIn(baseDir, true)
	})
	m.Item(l10n.T(createFile)).OnClick(func() {
		a.CreateUntitledItemIn(baseDir, false)
	})
}

func fileBlankContextMenu(a *app.App) func(*ui.Menu) {
	return func(m *ui.Menu) {
		stylePopoverMenu(m)
		fileImportAndCreateMenuItems(m, a, fileBlankCreateBaseDir(a))
	}
}

func fileBlankCreateBaseDir(a *app.App) string {
	if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok && !target.Missing {
		if root, rootIsDir, _, hasRoot := a.RootForPath(target.Path); hasRoot && rootIsDir {
			return root
		}
		return ""
	}
	if tab := a.ActiveTab(); tab != nil {
		if root, rootIsDir, _, hasRoot := a.RootForPath(tab.Path); hasRoot && rootIsDir {
			return root
		}
	}
	return ""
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

		m.Item(platform.FileManagerActionLabel()).OnClick(func() {
			if err := openInFileManager(row.Path, row.IsDir); err != nil {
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
	finished := false

	cancel := func() {
		if finished {
			return
		}
		finished = true
		a.CancelRename(row.Path)
	}
	commit := func() {
		if finished {
			return
		}
		finished = true
		next := strings.TrimSpace(draft.Peek())
		if next == "" || next == row.Name {
			a.CancelRename(row.Path)
			return
		}
		a.RenameWorkspaceItem(row.Path, next, row.IsDir)
	}

	in := ui.TextInputBase(draft).
		OnSubmit(commit).
		OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEscape:
				cancel()
				return true
			case ui.KeyTab:
				commit()
				return true
			}
			return false
		})
	in.Label(l10n.T("重命名")).Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(22),
		s.Padding(1, 6),
		s.Radius(5),
		s.Overflow(s.Clip),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1.5),
		s.BorderColor(popoverMenuAccentBlue),
		s.FontSize(13),
		s.FontWeight(s.Weight(400)),
		s.TextColor(appPalette.TextPrimary),
		s.CaretColor(appPalette.TextPrimary),
	).OnPressOutside(commit)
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

func workspaceDeleteDialog(a *app.App, deleting *ui.Signal[fileActionTarget], target fileActionTarget, panel ui.Element) {
	failure := ui.NewSignal("")
	busy := ui.NewSignal(false)
	closed := false
	ui.OnCleanup(func() { closed = true })

	title := l10n.T("删除文件")
	message := l10n.F("确定要删除「%s」吗？此操作无法撤销。", target.Name)
	if target.IsDir {
		title = l10n.T("删除文件夹")
		message = l10n.F("确定要删除文件夹「%s」及其全部内容吗？此操作无法撤销。", target.Name)
	}

	confirm := func() {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		failure.Set("")
		a.DeleteWorkspaceItem(target.Path, target.IsDir, func(err error) {
			if closed {
				return
			}
			busy.Set(false)
			if err != nil {
				failure.Set(l10n.F("删除失败：%s", err.Error()))
				return
			}
			deleting.Set(fileActionTarget{})
		})
	}

	panel.Label(title).Style(
		s.Width(360),
		s.Padding(20),
		s.Gap(12),
		s.Radius(14),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.PopoverBorder),
		popoverElevation(),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(15.5), s.FontWeight(s.Semibold), s.TextColor(appPalette.TextPrimary))
		ui.Text(message).Style(s.FontSize(13), s.TextColor(appPalette.TextSecondary), s.LineHeight(1.5))
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure).Style(s.TextColor(appPalette.DangerText), s.FontSize(12))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End), s.MarginTop(4)).Children(func() {
			ui.Button(l10n.T("取消")).Disabled(busy).Style(
				s.Radius(appPalette.CardRadius),
				s.Background(appPalette.ControlBg),
				s.BorderWidth(1),
				s.BorderColor(appPalette.ButtonBorder),
				s.TextColor(appPalette.TextPrimary),
				s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
				s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.97)),
			).OnClick(func() { deleting.Set(fileActionTarget{}) })
			ui.Button(l10n.T("确认删除")).Disabled(busy).Style(
				s.Radius(appPalette.CardRadius),
				s.Background(s.Hex("#DC2626")),
				s.TextColor(s.RGB(255, 255, 255)),
				s.Hover(s.Background(s.Hex("#B91C1C"))),
				s.Pressed(s.Background(s.Hex("#991B1B")), s.Scale(0.97)),
			).OnClick(confirm).Focus()
		})
	})
}
