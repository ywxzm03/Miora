package ui

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/l10n"
)

// isWelcomeState 判断应用是否仍处于启动欢迎页。
func isWelcomeState(a *app.App) bool {
	return a.ActiveTabID.Get() == "" && a.WorkspaceRoot.Get() == ""
}

// workspaceEmptyView 在工作区已打开但所有标签关闭时显示空画布。
func workspaceEmptyView() {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(0, 0, 36, 0),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		ui.Icon(iconBrandHash).Style(
			s.Width(52),
			s.Height(52),
			s.TextColor(appPalette.EmptyBrandMark),
		)
	})
}

// welcomeScreenView 渲染欢迎页与最近打开的文件夹。
func welcomeScreenView(a *app.App) {
	bar := ui.Current().TitleBar()

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		ui.Box().DragWindow().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Width(s.Fill), s.Height(topBarHeight(bar.Get())), s.NoShrink(true))
		}))

		ui.Column().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinHeight(0),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(0, 36, 64, 36),
		).Children(func() {
			ui.Column().Style(
				s.Width(460),
				s.MaxWidth(s.Fill),
				s.Align(s.Center),
				s.Gap(44),
			).Children(func() {
				welcomeHero(a)
				ui.Show(func() bool { return len(a.RecentDirs.Get()) > 0 }, func() {
					welcomeRecentSection(a)
				})
			})
		})
	})
}

func mdxBrandIconTile() {
	ui.Box().Style(
		s.Width(56),
		s.Height(56),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(15),
		s.Background(ld("#2C2C31", "#0F1013")),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(s.LightDark(s.Transparent, s.RGBA(255, 255, 255, 0.12))),
		s.Shadow(
			s.BoxShadow{Y: 1, Blur: 2, Color: appPalette.PopoverShadow1},
			s.BoxShadow{Y: 8, Blur: 22, Color: appPalette.PopoverShadow2},
		),
	).Children(func() {
		ui.Icon(iconBrandHash).Style(s.Width(30), s.Height(30), s.TextColor(s.Hex("#FFFFFF")))
	})
}

func welcomeHero(a *app.App) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		mdxBrandIconTile()
		ui.Text("MDX").Style(
			s.MarginTop(20),
			s.FontSize(26),
			s.FontWeight(s.Weight(650)),
			s.LetterSpacing(0.6),
			s.TextColor(appPalette.TextPrimary),
			s.NoWrap(true),
		)
		ui.Text(l10n.T("一款轻量级 Markdown 编辑器")).Style(
			s.MarginTop(6),
			s.FontSize(13),
			s.TextColor(appPalette.TextMuted),
			s.NoWrap(true),
		)
		ui.Box().Style(s.MarginTop(28)).Children(func() {
			welcomeOpenActions(a)
		})
	})
}

func welcomeOpenActions(a *app.App) {
	// macOS 支持文件与文件夹混选
	if a.SupportsUnifiedOpen() {
		welcomeActionButton(l10n.T("打开"), ui.ShortcutText(ui.Cmd, ui.KeyO), true, a.OpenAnyDialog)
		return
	}

	// Windows 的文件与文件夹选择器相互独立
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		welcomeActionButton(l10n.T("打开文件"), ui.ShortcutText(ui.Cmd, ui.KeyO), true, a.OpenFilesDialog)
		welcomeActionButton(l10n.T("打开文件夹"), ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyO), false, a.OpenFolderDialog)
	})
}

func welcomeActionButton(label, shortcut string, primary bool, onClick func()) {
	bg, bgHover, border, borderHover := appPalette.ControlBg, appPalette.HoverBg, appPalette.ButtonBorder, appPalette.ButtonBorderHover
	text, hint := appPalette.TextPrimary, appPalette.TextMuted
	if primary {
		bg, bgHover = appPalette.BrandTileBg, appPalette.PrimaryButtonHover
		border, borderHover = bg, bgHover
		text, hint = appPalette.PrimaryText, appPalette.PrimaryHint
	}
	ui.Row().Label(label).Role(ui.RoleButton).Style(
		s.Height(36),
		s.Padding(0, 16),
		s.Gap(10),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(10),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(border),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		s.Hover(s.Background(bgHover), s.BorderColor(borderHover)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(
			s.FontSize(13),
			s.FontWeight(s.Weight(500)),
			s.TextColor(text),
			s.NoWrap(true),
		)
		ui.Text(shortcut).Style(
			s.FontSize(12),
			s.TextColor(hint),
			s.NoWrap(true),
		)
	})
}

func welcomeRecentSection(a *app.App) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Padding(0, 4)).Children(func() {
			ui.Text(l10n.T("最近打开")).Style(
				s.FontSize(12),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextMuted),
			)
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.For(a.RecentDirs, func(dir string) string { return dir }, func(dir string) {
				newRecentRemoval(a, dir, recentRemoveMotion).Render(func(removing func() bool, remove func()) {
					recentDirRow(a, dir, removing, remove)
				})
			})
		})
	})
}

func recentDirRow(a *app.App, dir string, removing func() bool, remove func()) {
	name := filepath.Base(dir)
	if name == "." || name == string(filepath.Separator) {
		name = dir
	}
	hovered := ui.NewSignal(false)
	pick := func(normal, hover s.Color) func() s.Color {
		return func() s.Color {
			if hovered.Get() {
				return hover
			}
			return normal
		}
	}
	ui.Row().Role(ui.RoleButton).Label(dir).Style(
		s.Width(s.Fill),
		s.Padding(11, 14),
		s.Gap(12),
		s.Align(s.Center),
		s.Radius(12),
		s.Background(pick(s.Transparent, appPalette.SelectionBg)),
		s.Cursor(s.CursorPointer),
	).OnHover(func(in bool) {
		hovered.Set(in)
	}).OnClick(func() {
		if !removing() {
			a.OpenFolderPath(dir)
		}
	}).Children(func() {
		ui.Icon(iconFolder).Style(
			s.Width(17),
			s.Height(17),
			s.TextColor(pick(appPalette.RecentIcon, appPalette.RecentIconHover)),
			s.NoShrink(true),
		)
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Gap(2),
		).Children(func() {
			ui.Text(name).Style(
				s.FontSize(13),
				s.FontWeight(s.Weight(500)),
				s.TextColor(pick(appPalette.RecentTitle, appPalette.RecentTitleHover)),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
			ui.Text(dir).Style(
				s.FontSize(11.5),
				s.TextColor(pick(appPalette.RecentPath, appPalette.RecentIconHover)),
				s.SingleLine(true),
				s.Ellipsis("..."),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
			recentRemoveButton(dir, removing, func() s.Color { return appPalette.RecentIconHover }, remove)
			ui.Icon(iconChevronRight).Label(l10n.F("打开最近文件夹 %s", dir)).Style(
				s.Width(13),
				s.Height(13),
				s.TextColor(pick(appPalette.RecentIcon, appPalette.RecentIconHover)),
			)
		})
	})
}
