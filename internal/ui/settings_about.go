package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/settings"
)

const (
	aboutAppVersion = "v0.0.1"
	aboutGitHubURL  = "https://github.com/example/miora"
)

func settingsAboutView(a *app.App) {
	c := ui.Current()
	initial := a.Settings.Peek().Updates

	autoCheckSignal := ui.NewSignal(initial.AutoCheck)
	autoDownloadSignal := ui.NewSignal(initial.AutoDownload)

	ui.Watch(func() settings.UpdateConfig { return a.Settings.Get().Updates }, func(cfg, _ settings.UpdateConfig) {
		if autoCheckSignal.Peek() != cfg.AutoCheck {
			autoCheckSignal.Set(cfg.AutoCheck)
		}
		if autoDownloadSignal.Peek() != cfg.AutoDownload {
			autoDownloadSignal.Set(cfg.AutoDownload)
		}
	})
	ui.Watch(autoCheckSignal.Get, func(on, prev bool) {
		if on == prev || on == a.Settings.Peek().Updates.AutoCheck {
			return
		}
		a.UpdateUpdateConfig(func(cfg *settings.UpdateConfig) { cfg.AutoCheck = on })
	})
	ui.Watch(autoDownloadSignal.Get, func(on, prev bool) {
		if on == prev || on == a.Settings.Peek().Updates.AutoDownload {
			return
		}
		a.UpdateUpdateConfig(func(cfg *settings.UpdateConfig) { cfg.AutoDownload = on })
	})

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(22, 26, 28, 26),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
			aboutBrandHero()

			aboutCardGroup(l10n.T("更新"), func() {
				aboutToggleRow(
					l10n.T("自动检查更新"),
					l10n.T("每天检查一次是否有新版本；上次检查：刚刚"),
					false,
					autoCheckSignal,
				)
				aboutToggleRow(
					l10n.T("自动下载并安装"),
					l10n.T("在后台下载新版本，下次打开时生效"),
					true,
					autoDownloadSignal,
				)
				aboutVersionRow(a)
			})

			aboutCardGroup(l10n.T("相关链接"), func() {
				aboutGitHubRow(func() {
					c.OpenURL(aboutGitHubURL)
				})
			})
		})
	})
}

func brandIconTile() {
	ui.Box().Style(
		s.Width(56),
		s.Height(56),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(15),
		s.Background(s.Hex("#FFFFFF")),
		s.Overflow(s.Clip),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.14))),
		s.Shadow(
			s.BoxShadow{Y: 1, Blur: 2, Color: appPalette.PopoverShadow1},
			s.BoxShadow{Y: 8, Blur: 22, Color: appPalette.PopoverShadow2},
		),
	).Children(func() {
		ui.Image(brandIconBitmap()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func aboutBrandHero() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(4, 0, 4, 0),
		s.Align(s.Center),
	).Children(func() {
		brandIconTile()

		ui.Text("Miora").Style(
			s.MarginTop(14),
			s.FontSize(21),
			s.FontWeight(s.Weight(650)),
			s.LetterSpacing(0.5),
			s.TextColor(appPalette.TextPrimary),
			s.NoWrap(true),
		)

		ui.Text(l10n.T("一款简约，轻量，且优雅的本地 Markdown 编辑器")).Style(
			s.MarginTop(5),
			s.FontSize(13),
			s.TextColor(appPalette.TextMuted),
			s.NoWrap(true),
		)
	})
}

func aboutCardGroup(title string, rows func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(
			s.Padding(0, 4),
			s.FontSize(12),
			s.FontWeight(s.Weight(600)),
			s.TextColor(appPalette.TextMuted),
		)

		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(12),
			s.Background(appPalette.CardBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
			s.Overflow(s.Clip),
		).Children(rows)
	})
}

func aboutToggleRow(title, subtitle string, divider bool, on *ui.Signal[bool]) {
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.MinHeight(62),
		s.Padding(12, 16),
		s.Gap(16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	)
	if divider {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(1, 0, 0, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
		)
	}
	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(13.5),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextPrimary),
			)
			ui.Text(subtitle).Style(
				s.FontSize(12),
				s.TextColor(appPalette.TextMuted),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Switch(on, "").Label(title)
		})
	})
}

func aboutVersionRow(a *app.App) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(52),
		s.Padding(0, 16),
		s.Gap(12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.BorderSubtle),
	).Children(func() {
		ui.Text(l10n.F("当前版本 %s", aboutAppVersion)).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.FontSize(13.5),
			s.FontWeight(s.Weight(500)),
			s.TextColor(appPalette.TextPrimary),
			s.NoWrap(true),
		)

		// 自动更新占位交互，后续接入真实更新器时替换回调即可
		aboutActionButton(l10n.T("检查更新"), func() {
			a.NotifyStatus(l10n.T("当前已是最新版本"))
		})
	})
}

func aboutActionButton(label string, onClick func()) {
	ui.Row().Label(label).Role(ui.RoleButton).Style(
		s.Height(30),
		s.Padding(0, 14),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(8),
		s.Background(appPalette.ControlBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.ButtonBorder),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(0, 0, 0, 0.22))}),
		s.TextColor(appPalette.TextPrimary),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Weight(500)), s.NoWrap(true))
	})
}

func aboutGitHubRow(onClick func()) {
	hovered := ui.NewSignal(false)
	ui.Row().Role(ui.RoleLink).Label("GitHub").Style(
		s.Width(s.Fill),
		s.MinHeight(54),
		s.Padding(11, 16),
		s.Gap(12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(appPalette.RowHoverBg)),
	).OnHover(hovered.Set).OnClick(onClick).Children(func() {
		ui.Icon(iconGitHub).Style(
			s.Width(18),
			s.Height(18),
			s.TextColor(appPalette.TextPrimary),
			s.NoShrink(true),
		)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text("GitHub").Style(
				s.FontSize(13.5),
				s.FontWeight(s.Weight(500)),
				s.TextColor(appPalette.TextPrimary),
				s.NoWrap(true),
			)
			ui.Text(l10n.T("查看项目源码与版本发布")).Style(
				s.FontSize(12),
				s.TextColor(appPalette.TextMuted),
			)
		})
		ui.Icon(iconExternalLink).Style(
			s.Width(14),
			s.Height(14),
			s.NoShrink(true),
			s.TextColor(func() s.Color {
				if hovered.Get() {
					return appPalette.TextPrimary
				}
				return appPalette.TextMuted
			}),
		)
	})
}
