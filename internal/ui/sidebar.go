package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
)

func sidebarView(a *app.App, vb *viewBridge) {
	c := ui.Current()
	bar := c.TitleBar()
	modeProgress := ui.AnimateTo(func() float32 {
		if a.SidebarMode.Get() == app.SidebarOutline {
			return 1
		}
		return 0
	}, workspaceMotion)

	sidebar := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(sidebarBackground(c, a)),
	)
	size := sidebar.Size()
	pointerY := ui.NewSignal[float32](-1)
	pointerInSidebar := ui.NewSignal(false)
	headerHovered := func() bool {
		y := pointerY.Get()
		return pointerInSidebar.Get() && y >= 0 && y < size.Get().Height*0.22
	}
	footerHovered := func() bool {
		y, height := pointerY.Get(), size.Get().Height
		return a.SidebarMode.Get() == app.SidebarFiles && pointerInSidebar.Get() && y >= height*0.67 && y < height
	}
	sidebar.OnHover(pointerInSidebar.Set).OnPointerMove(func(_, y float32) {
		pointerY.Set(y)
	}).Children(func() {
		// macOS 隐藏标题栏时为红绿灯预留拖拽区；Windows 无需此区域
		ui.Show(func() bool { return bar.Get().Left > 0 }, func() {
			ui.Box().DragWindow().Style(s.Dynamic(func() s.Attr {
				b := bar.Get()
				h := max(b.Bottom+4, 28)
				return s.Of(s.Width(s.Fill), s.Height(h), s.NoShrink(true))
			}))
		})

		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			h := float32(38)
			if b.Left == 0 {
				h = topBarHeight(b)
			}
			return s.Of(
				s.Width(s.Fill),
				s.Height(h),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Overflow(s.Clip),
				s.NoShrink(true),
			)
		})).Children(func() {
			sidebarHeaderContent(a, headerHovered, modeProgress)
			ui.Show(a.SearchOpen, func() {
				sidebarSearchView(a)
			})
		})

		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			sidebarModeLayers(a, modeProgress, 10, func() {
				fileTreeView(a, vb, footerHovered)
			}, func() {
				outlineTreeView(a, vb)
			})
		})
	})
}

// sidebarModeLayers 保留正在淡出的面板，使快速切换可以从当前位置反向播放
func sidebarModeLayers(a *app.App, progress *ui.Animated, travel float32, files, outline func()) {
	layer := func(mode app.SidebarMode, offset float32, content func()) {
		active := func() bool { return a.SidebarMode.Get() == mode }
		inactive := func() bool { return !active() }
		opacity := func() float32 {
			if mode == app.SidebarFiles {
				return 1 - progress.Get()
			}
			return progress.Get()
		}
		ui.Show(func() bool { return active() || opacity() > 0 }, func() {
			ui.Box().IgnoreInput(inactive).AccessHidden(inactive).Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Opacity(opacity),
				s.Pose(func() s.Transform { return s.Transform{X: (1 - opacity()) * offset} }),
			).Children(content)
		})
	}
	layer(app.SidebarFiles, -travel, files)
	layer(app.SidebarOutline, travel, outline)
}

func sidebarHeaderContent(a *app.App, hovered func() bool, modeProgress *ui.Animated) {
	headerOpacity := ui.AnimateTo(func() float32 {
		if a.SearchOpen.Get() {
			return 0
		}
		return 1
	}, workspaceMotion)
	ui.Row().Style(s.Position(s.Absolute), s.Insets(0), s.Align(s.Center), s.Justify(s.Center), s.Opacity(headerOpacity.Get)).
		IgnoreInput(a.SearchOpen).AccessHidden(a.SearchOpen).Children(func() {
		filesTitle := "文件"
		if l10n.Current() == l10n.En {
			filesTitle = "Files"
		}
		sidebarModeLayers(a, modeProgress, 0, func() { sidebarTitle(filesTitle) }, func() { sidebarTitle(l10n.T("大纲")) })

		ui.Show(hovered, func() {
			sidebarHeaderButton(s.Left(10), l10n.T("切换侧栏视图"), a.ToggleSidebarMode, func() {
				ui.Show(func() bool { return a.SidebarMode.Get() == app.SidebarFiles }, func() {
					ui.Icon(icons.SwitchToOutline).Style(s.Width(17), s.Height(17), s.TextColor(appPalette.HeaderIcon))
				}, func() {
					ui.Icon(icons.SwitchToFiles).Style(s.Width(18), s.Height(18), s.TextColor(appPalette.OutlineToggleIcon))
				})
			})
			sidebarHeaderButton(s.Right(10), l10n.T("搜索"), a.ToggleSearchOpen, func() {
				ui.Icon(icons.Search).Style(s.Width(16), s.Height(16), s.TextColor(appPalette.HeaderIcon))
			})
		})
	})
}

func sidebarTitle(label string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(
			s.FontSize(13),
			s.FontWeight(s.Weight(600)),
			s.LetterSpacing(0.2),
			s.TextColor(appPalette.TextPrimary),
			s.NoWrap(true),
		)
	})
}

var sidebarSearchMotion = s.Of(
	ui.Animate(&ui.Transition{Pose: true, Animation: workspaceMotion}),
	s.Enter(s.TranslatePercent(100, 0)),
	s.Exit(s.TranslatePercent(100, 0)),
)

// sidebarSearchView 从右向左滑入展开并覆盖侧栏标题与左侧图标
func sidebarSearchView(a *app.App) {
	ui.Row().Style(
		s.Position(s.Absolute), s.Insets(0), s.Padding(0, 10), s.ZIndex(1),
		s.Align(s.Center), s.Gap(4), sidebarSearchMotion,
	).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.TextInput(a.SearchQuery).
				Placeholder(l10n.T("搜索...")).
				Label(l10n.T("侧栏搜索")).
				OnChange(a.RebuildFileRows).
				Style(
					s.Width(s.Fill), s.MinWidth(0), s.Height(30), s.Padding(0, 8, 0, 28),
					s.Radius(appPalette.CardRadius), s.Background(appPalette.HoverBg),
					s.TextColor(appPalette.TextPrimary), s.CaretColor(appPalette.TextPrimary), s.FontSize(13),
				).OnKey(func(event ui.KeyEvent) bool {
				if event.Key != ui.KeyEscape {
					return false
				}
				a.ToggleSearchOpen()
				return true
			}).Focus()
			ui.Row().Style(s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.Align(s.Center)).
				IgnoreInput(true).Children(func() {
				ui.Icon(icons.Search).Style(s.Width(14), s.Height(14), s.TextColor(appPalette.TextMuted))
			})
		})
		ui.Box().Label(l10n.T("取消搜索")).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(a.ToggleSearchOpen).Children(func() {
			ui.Icon(icons.Close).Style(s.Width(15), s.Height(15))
		})
	})
}

func sidebarHeaderButton(edge s.Attr, label string, click, icon func()) {
	ui.Row().Style(s.Position(s.Absolute), edge, s.Top(0), s.Bottom(0), s.Align(s.Center), hoverRevealMotion).Children(func() {
		ui.Box().Label(label).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(click).Children(icon)
	})
}

// sidebarEmptyNotice 在两个面板中保持相同位置的空状态提示。
func sidebarEmptyNotice(text func() string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(28, 12),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(text).Style(
			s.FontSize(13),
			s.TextColor(appPalette.TextMuted),
		)
	})
}
