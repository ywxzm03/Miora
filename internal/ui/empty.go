package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/l10n"
)

// workspaceEmptyView 在所有标签关闭时显示空画布、Miora 水印与极简快捷键提示。
func workspaceEmptyView() {
	c := ui.Current()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(20),
		s.Padding(0, 0, 36, 0),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		ui.Image(func() ui.ImageSource {
			return brandWatermarkBitmap(c.Theme().Dark)
		}).Fit(ui.Contain).Style(
			s.Width(84),
			s.Height(84),
		)

		ui.Row().Style(s.Align(s.Center), s.Gap(18), s.Opacity(0.72)).Children(func() {
			emptyShortcutHint(l10n.T("打开文件"), ui.ShortcutText(ui.Cmd, ui.KeyO))
			emptyShortcutHint(l10n.T("打开文件夹"), ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyO))
		})
	})
}

func emptyShortcutHint(label, shortcut string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(label).Unselectable().Style(
			s.FontSize(12),
			s.TextColor(appPalette.TextMuted),
			s.NoWrap(true),
		)
		ui.Box().Style(
			s.Padding(2, 6),
			s.Radius(5),
			s.Background(appPalette.HoverBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.Hairline),
		).Children(func() {
			ui.Text(shortcut).Unselectable().Style(
				s.FontSize(11),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextMuted),
				s.NoWrap(true),
			)
		})
	})
}
