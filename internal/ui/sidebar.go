package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func sidebarView(a *app.App, vb *viewBridge) {
	bar := ui.Current().TitleBar()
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
		s.Background(lightPalette.SidebarBg),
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
		// On macOS with TitleBarHiddenInset, reserve a clean draggable clearance strip above
		// the sidebar header so traffic lights never collide with the left switcher icon
		// or push the centered "文件" / "大纲" title off-center. On Windows/fullscreen b.Left == 0.
		ui.Show(func() bool { return bar.Get().Left > 0 }, func() {
			ui.Box().DragWindow().Style(s.Dynamic(func() s.Attr {
				b := bar.Get()
				h := max(b.Bottom+4, 28)
				return s.Of(s.Width(s.Fill), s.Height(h), s.NoShrink(true))
			}))
		})

		// Keep the title centered while either header control is hidden.
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			h := float32(40)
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
	ui.Row().Style(s.Position(s.Absolute), s.Insets(0), s.Align(s.Center), s.Justify(s.Center)).
		IgnoreInput(a.SearchOpen).AccessHidden(a.SearchOpen).Children(func() {
		sidebarModeLayers(a, modeProgress, 0, func() { sidebarTitle("文件") }, func() { sidebarTitle("大纲") })

		ui.Show(hovered, func() {
			sidebarHeaderButton(s.Left(12), "切换侧栏视图", a.ToggleSidebarMode, func() {
				ui.Show(func() bool { return a.SidebarMode.Get() == app.SidebarFiles }, func() {
					ui.Icon(iconSwitchToOutline).Style(s.Width(18), s.Height(18), s.TextColor(lightPalette.HeaderIcon))
				}, func() {
					ui.Icon(iconSwitchToFiles).Style(s.Width(18), s.Height(18), s.TextColor(lightPalette.OutlineToggleIcon))
				})
			})
			sidebarHeaderButton(s.Right(12), "搜索", a.ToggleSearchOpen, func() {
				ui.Icon(iconSearch).Style(s.Width(18), s.Height(18), s.TextColor(lightPalette.HeaderIcon))
			})
		})
	})
}

func sidebarTitle(label string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(14.5), s.FontWeight(s.Weight(400)), s.TextColor(lightPalette.TextPrimary), s.NoWrap(true))
	})
}

var sidebarSearchMotion = s.Of(
	ui.Animate(&ui.Transition{Pose: true, Animation: workspaceMotion}),
	s.Enter(s.TranslatePercent(100, 0)),
	s.Exit(s.TranslatePercent(100, 0)),
)

// sidebarSearchView 从右向左滑入展开并覆盖侧栏标题与左侧图标
func sidebarSearchView(a *app.App) {
	ui.Themed(ui.LightTheme()).Style(
		s.Position(s.Absolute), s.Insets(0), s.Padding(0, 12), s.ZIndex(1), s.Direction(s.Horizontal),
		s.Align(s.Center), s.Gap(4), s.Background(lightPalette.SidebarBg), sidebarSearchMotion,
	).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.TextInput(a.SearchQuery).
				Placeholder("搜索...").
				Label("侧栏搜索").
				OnChange(a.RebuildFileRows).
				Style(
					s.Width(s.Fill), s.MinWidth(0), s.Height(30), s.Padding(0, 8, 0, 28),
					s.Radius(lightPalette.CardRadius), s.Background(lightPalette.HoverBg),
					s.TextColor(lightPalette.TextPrimary), s.CaretColor(lightPalette.TextPrimary), s.FontSize(13),
				).OnKey(func(event ui.KeyEvent) bool {
				if event.Key != ui.KeyEscape {
					return false
				}
				a.ToggleSearchOpen()
				return true
			}).Focus()
			ui.Row().Style(s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.Align(s.Center)).
				IgnoreInput(true).Children(func() {
				ui.Icon(iconSearch).Style(s.Width(15), s.Height(15), s.TextColor(lightPalette.TextMuted))
			})
		})
		ui.Box().Label("取消搜索").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(a.ToggleSearchOpen).Children(func() {
			ui.Icon(iconClose).Style(s.Width(17), s.Height(17))
		})
	})
}

func sidebarHeaderButton(edge s.Attr, label string, click, icon func()) {
	ui.Row().Style(s.Position(s.Absolute), edge, s.Top(0), s.Bottom(0), s.Align(s.Center)).Children(func() {
		ui.Box().Label(label).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(click).Children(icon)
	})
}

// sidebarEmptyNotice renders centered empty-state text at an identical position in both Files and Outline panels.
func sidebarEmptyNotice(text func() string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(28, 12),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(text).Style(
			s.FontSize(13),
			s.TextColor(lightPalette.TextMuted),
		)
	})
}
