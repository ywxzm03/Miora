package ui

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/fileio"
	"mdx/internal/platform"
)

const (
	fileFooterHeight = 40
	createFile       = "新建文件"
	createFolder     = "新建文件夹"
)

// fileFooterView 在文件页底部悬浮时显示工作区切换和文件操作
func fileFooterView(a *app.App) {
	c := ui.Current()
	hovered := ui.NewSignal(false)
	folderMenu := ui.NewSignal(false)
	actionsMenu := ui.NewSignal(false)
	creating := ui.NewSignal("")

	ui.Box().Style(s.Width(s.Fill), s.Height(fileFooterHeight), s.NoShrink(true)).
		OnHover(hovered.Set).Children(func() {
		// 菜单在工具栏上方打开，指针移入菜单后仍需保留锚点
		ui.Show(func() bool { return hovered.Get() || folderMenu.Get() || actionsMenu.Get() }, func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Background(lightPalette.SidebarBg),
				s.BorderWidth(1, 0, 0, 0), s.BorderStyle(s.Solid), s.BorderColor(lightPalette.BorderSubtle),
			).Children(func() {
				fileFolderMenu(a, folderMenu)
				fileActionsMenu(c, a, actionsMenu, creating)
			})
		})
	})

	ui.DialogFor(creating, func(kind string, panel ui.Element) {
		workspaceCreateDialog(a, creating, kind, panel)
	})
}

func fileFolderMenu(a *app.App, open *ui.Signal[bool]) {
	ui.Box().Label("切换文件夹").Style(
		s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 12),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(lightPalette.HoverBg)),
	).PopoverMenuButton(func(m *ui.Menu) {
		root := a.WorkspaceRoot.Peek()
		recent := a.RecentDirs.Peek()
		for _, dir := range recent {
			m.Item(filepath.Base(dir)).Subtitle(dir).Radio(dir == root).OnClick(func() {
				if dir != root {
					a.OpenFolderPath(dir)
				}
			})
		}
		if len(recent) > 0 {
			m.Separator()
		}
		m.Item("打开文件夹…").OnClick(a.OpenFolderDialog)
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop},
	}).Children(func() {
		ui.Text(func() string {
			if root := a.WorkspaceRoot.Get(); root != "" {
				return filepath.Base(root)
			}
			return "打开文件夹"
		}).Style(s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"), s.TextColor(lightPalette.TextSecondary))
	})
}

func fileActionsMenu(c *ui.Context, a *app.App, open *ui.Signal[bool], creating *ui.Signal[string]) {
	ui.Box().Label("文件操作").Style(
		s.Width(fileFooterHeight), s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(0, 0, 0, 1), s.BorderStyle(s.Solid), s.BorderColor(lightPalette.BorderSubtle),
		s.TextColor(lightPalette.TextSecondary), s.Cursor(s.CursorPointer), s.Hover(s.Background(lightPalette.HoverBg)),
	).PopoverMenuButton(func(m *ui.Menu) {
		root := a.WorkspaceRoot.Peek()
		m.Item(createFile).Disabled(root == "").OnClick(func() { creating.Set(createFile) })
		m.Item(createFolder).Disabled(root == "").OnClick(func() { creating.Set(createFolder) })
		m.Separator()
		m.Item("打开文件").OnClick(a.OpenFilesDialog)
		m.Item("打开文件夹").OnClick(a.OpenFolderDialog)
		m.Separator()

		path, relative := workspaceActionPath(a, root)
		m.Item("复制路径").Disabled(path == "").OnClick(func() { c.WriteClipboard(path) })
		m.Item("复制相对路径").Disabled(path == "").OnClick(func() { c.WriteClipboard(relative) })
		m.Item(platform.FileManagerActionLabel()).Disabled(path == "").OnClick(func() {
			if err := platform.OpenInFileManager(path, path == root); err != nil {
				a.NotifyStatus("打开位置失败：" + err.Error())
			}
		})
	}, ui.PopoverMenuButtonOptions{
		Open: open, Placement: ui.Placement{Side: ui.SideTop, Align: s.End},
	}).Children(func() {
		ui.Icon(iconFileActions).Style(s.Width(16), s.Height(16))
	})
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

func workspaceCreateDialog(a *app.App, creating *ui.Signal[string], kind string, panel ui.Element) {
	name := ui.NewSignal("")
	failure := ui.NewSignal("")
	busy := ui.NewSignal(false)
	directory := kind == createFolder
	closed := false
	ui.OnCleanup(func() { closed = true })

	submit := func() {
		if busy.Peek() || strings.TrimSpace(name.Peek()) == "" {
			return
		}
		busy.Set(true)
		failure.Set("")
		a.CreateWorkspaceItem(name.Peek(), directory, func(err error) {
			if closed {
				return
			}
			busy.Set(false)
			switch {
			case err == nil:
				creating.Set("")
			case errors.Is(err, fileio.ErrInvalidEntryName):
				failure.Set("请输入有效的名称")
			case errors.Is(err, fs.ErrExist):
				failure.Set("当前文件夹已有同名项目")
			default:
				failure.Set(kind + "失败：" + err.Error())
			}
		})
	}

	panel.Label(kind).Style(s.Width(340), s.Padding(18), s.Gap(12)).Children(func() {
		ui.Text(kind).Style(s.FontSize(16), s.FontWeight(s.Semibold))
		placeholder := "Markdown 文件名"
		if directory {
			placeholder = "文件夹名称"
		}
		ui.TextInput(name).Placeholder(placeholder).OnSubmit(submit).Label("新名称").
			Style(s.Width(s.Fill)).Disabled(busy).Focus()
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure).Style(s.TextColor(s.Hex("#B91C1C")), s.FontSize(12))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { creating.Set("") })
			ui.Button("创建").Disabled(func() bool { return busy.Get() || strings.TrimSpace(name.Get()) == "" }).OnClick(submit)
		})
	})
}
