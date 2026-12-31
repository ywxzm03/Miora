package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
)

func mountUnsavedPromptDialog(a *app.App) {
	shown := ui.NewSignal[*app.UnsavedPrompt](nil)
	ui.Watch(a.UnsavedPrompt.Get, func(p, _ *app.UnsavedPrompt) {
		shown.Set(p)
	})
	ui.Watch(shown.Get, func(p, prev *app.UnsavedPrompt) {
		if prev == nil || p != nil {
			return
		}
		cur := a.UnsavedPrompt.Peek()
		if cur == nil {
			return
		}
		if cur.Saving.Peek() {
			shown.Set(cur)
			return
		}
		a.ResolveUnsavedPrompt(app.ChoiceCancel)
	})
	ui.DialogFor(shown, func(prompt *app.UnsavedPrompt, panel ui.Element) {
		unsavedPromptDialog(a, prompt, panel)
	})
}

func unsavedPromptDialog(a *app.App, prompt *app.UnsavedPrompt, panel ui.Element) {
	multi := len(prompt.Titles) > 1
	title := l10n.T("未保存文件")
	message := l10n.F("「%s」有尚未保存的更改，关闭前是否保存？", prompt.Titles[0])
	saveLabel := l10n.T("保存")
	if multi {
		title = l10n.T("未保存的文件")
		message = l10n.F("有 %d 个文件尚未保存，关闭前是否保存？", len(prompt.Titles))
		saveLabel = l10n.T("全部保存")
	}

	panel.Label(title).Style(
		s.Width(380),
		s.Padding(20, 22, 18, 22),
		s.Gap(12),
		s.Radius(14),
		s.Background(appPalette.SurfaceElevated),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.PopoverBorder),
		popoverElevation(),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(15.5),
				s.FontWeight(s.Semibold),
				s.TextColor(appPalette.TextPrimary),
			)
			ui.Text(message).Style(
				s.FontSize(13),
				s.LineHeight(1.5),
				s.TextColor(appPalette.TextSecondary),
			)
		})
		if multi {
			rowBg := ld("#F5F5F7", "#2F2F2F")
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(156)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, name := range prompt.Titles {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Gap(8),
							s.Padding(8, 11),
							s.Radius(appPalette.CardRadius),
							s.Background(rowBg),
						).Children(func() {
							ui.Icon(icons.Doc).Style(
								s.Width(15),
								s.Height(15),
								s.TextColor(appPalette.TextMuted),
								s.NoShrink(true),
							)
							ui.Text(name).Style(
								s.Grow(1),
								s.MinWidth(0),
								s.FontSize(13),
								s.FontWeight(s.Weight(450)),
								s.TextColor(appPalette.TextPrimary),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
						})
					}
				})
			})
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.MarginTop(4),
		).Children(func() {
			ui.Button(l10n.T("不保存")).Disabled(prompt.Saving).Style(
				s.Padding(6, 10),
				s.Radius(appPalette.CardRadius),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.FontSize(13),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.DangerText),
				s.Hover(s.Background(appPalette.DangerBg)),
				s.Pressed(s.Scale(0.97)),
			).OnClick(func() {
				a.ResolveUnsavedPrompt(app.ChoiceDiscard)
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button(l10n.T("取消")).Disabled(prompt.Saving).Style(
					s.Padding(6, 14),
					s.Radius(appPalette.CardRadius),
					s.Background(appPalette.ControlBg),
					s.BorderWidth(1),
					s.BorderColor(appPalette.ButtonBorder),
					s.FontSize(13),
					s.FontWeight(s.Weight(500)),
					s.TextColor(appPalette.TextPrimary),
					s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
					s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.97)),
				).OnClick(func() {
					a.ResolveUnsavedPrompt(app.ChoiceCancel)
				})

				ui.Button(func() string {
					if prompt.Saving.Get() {
						return l10n.T("保存中…")
					}
					return saveLabel
				}).Disabled(prompt.Saving).Style(
					s.Padding(6, 14),
					s.Radius(appPalette.CardRadius),
					s.Background(appPalette.BrandTileBg),
					s.BorderWidth(0),
					s.FontSize(13),
					s.FontWeight(s.Weight(500)),
					s.TextColor(appPalette.PrimaryText),
					s.Hover(s.Background(appPalette.PrimaryButtonHover)),
					s.Pressed(s.Background(appPalette.PrimaryButtonPressed), s.Scale(0.97)),
				).OnClick(func() {
					a.ResolveUnsavedPrompt(app.ChoiceSave)
				}).Focus()
			})
		})
	})
}
