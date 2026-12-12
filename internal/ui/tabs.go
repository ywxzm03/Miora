package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func rightHeaderView(
	a *app.App,
	sidebarReveal *ui.Animated,
	sidebarWidth func() float32,
	controlsHovered func() bool,
	immersive *ui.Animated,
) {
	bar := ui.Current().TitleBar()

	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		leftPad := 12 + 4*sidebarReveal.Get()
		if b.Left > 0 {
			leftPad = max(leftPad, b.Left+14-sidebarWidth())
		}
		rightPad := max(b.Right, 8) + 8
		normalHeight := readerHeaderHeight(b)
		return s.Of(
			s.Width(s.Fill),
			s.Height(normalHeight*(1-immersive.Get())),
			s.Padding(0, rightPad, 0, leftPad),
			s.Align(s.Center),
			s.NoShrink(true),
			s.Background(lightPalette.EditorBg),
			s.Overflow(s.Clip),
		)
	})).Children(func() {
		ui.Show(func() bool { return !a.ImmersiveMode.Get() }, func() {
			rightHeaderControls(a, controlsHovered)
		})
	})
}

func immersiveExitControl(a *app.App, controlsHovered func() bool) {
	bar := ui.Current().TitleBar()
	ui.Show(func() bool { return a.ImmersiveMode.Get() && controlsHovered() }, func() {
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Right(func() float32 { return max(bar.Get().Right, 8) + 8 }),
			s.Top(0),
			s.Height(func() float32 { return topBarHeight(bar.Get()) }),
			s.Align(s.Center),
			s.ZIndex(2),
		).Children(func() {
			immersiveToggleButton(a, true)
		})
	})
}

// immersiveDragRegion 在沉浸模式隐藏标题栏后保留窗口顶部的拖拽区域
func immersiveDragRegion(pointerInReader *ui.Signal[bool], pointer *ui.Signal[ui.Point]) {
	bar := ui.Current().TitleBar()
	var handle ui.Element
	handle = ui.Box().DragWindow().Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Right(func() float32 {
			return max(bar.Get().Right, 8) + 8 + iconButtonSize + 8
		}),
		s.Top(0),
		s.Height(readerHeaderMinHeight),
		s.ZIndex(1),
	).OnPointerMove(func(x, y float32) {
		pointerInReader.Set(true)
		wx, wy := handle.LocalToWindow(x, y)
		pointer.Set(ui.Point{X: wx, Y: wy})
	})
}

var headerControlsMotion = s.Of(
	ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: workspaceMotion}),
	s.Enter(s.Translate(0, -8), s.Opacity(0)),
	s.Exit(s.Translate(0, -8), s.Opacity(0)),
)

func rightHeaderControls(a *app.App, controlsHovered func() bool) {
	isActive := ui.NewSelector(a.ActiveTabID)
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8), s.Align(s.Center), headerControlsMotion).Children(func() {
		// Scrollable horizontal tab strip with trailing drag space.
		ui.Row().Role(ui.RoleTabList).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Gap(4),
			s.Align(s.Center),
			s.Overflow(s.ScrollX),
		).Children(func() {
			ui.For(a.Tabs, func(tab *app.Tab) string { return tab.ID }, func(tab *app.Tab) {
				tabItemView(a, tab, isActive)
			})
			// Dedicated draggable spacer after tabs.
			ui.Box().DragWindow().Style(s.Grow(1), s.MinWidth(24), s.Height(s.Fill))
		})

		// Reserve the controls' width so hovering cannot shift the tab strip.
		ui.Show(func() bool { return a.ActiveTabID.Get() != "" }, func() {
			const buttonGap = 6
			ui.Row().Style(s.Width(3*iconButtonSize+2*buttonGap), s.Gap(buttonGap), s.Align(s.Center), s.NoShrink(true)).
				Children(func() {
					ui.Show(controlsHovered, func() {
						ui.Box().Label("切换侧边栏").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
							a.ToggleSidebarOpen()
						}).Children(func() {
							ui.Icon(iconSidebarToggle).Style(s.Width(17), s.Height(17))
						})

						// Pure UI mode toggle icon (Edit <-> Preview).
						ui.Box().Label("切换模式").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
							a.ToggleViewMode()
						}).Children(func() {
							ui.Show(func() bool { return a.ViewMode.Get() == app.ModeEdit }, func() {
								ui.Icon(iconModePreview).Style(s.Width(17), s.Height(17))
							}, func() {
								ui.Icon(iconModeEdit).Style(s.Width(17), s.Height(17))
							})
						})

						immersiveToggleButton(a, false)
					})
				})
		})
	})
}

func immersiveToggleButton(a *app.App, exit bool) {
	icon := iconImmersiveEnter
	if exit {
		icon = iconImmersiveExit
	}
	ui.Box().Label("切换沉浸模式").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(a.ToggleImmersiveMode).Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17))
	})
}

var tabSlide = ui.Animate(&ui.Transition{
	Position:  true,
	Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
})

func tabItemView(a *app.App, tab *app.Tab, isActive *ui.Selector[string]) {
	ui.Row().Role(ui.RoleTab).Label("标签 "+tab.Title).Style(tabSlide, s.Dynamic(func() s.Attr {
		base := s.Of(
			s.Height(30),
			s.Padding(0, 8, 0, 10),
			s.Gap(6),
			s.Align(s.Center),
			s.Radius(lightPalette.CardRadius),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
		)
		return selectablePillStyle(isActive.Is(tab.ID), base)
	})).OnClick(func() {
		a.SelectTab(tab.ID)
	}).Children(func() {
		// Document icon with top-left blue dirty dot when unsaved edits exist.
		ui.Box().Style(
			s.Width(16),
			s.Height(16),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Icon(iconDoc).Style(s.Width(15), s.Height(15))
			ui.Show(tab.Dirty, func() {
				ui.Box().Style(s.Dynamic(func() s.Attr {
					ring := lightPalette.EditorBg
					if isActive.Is(tab.ID) {
						ring = lightPalette.SelectionBg
					}
					return s.Of(
						s.Position(s.Absolute),
						s.Top(-1),
						s.Left(-1),
						s.Width(6),
						s.Height(6),
						s.Radius(lightPalette.PillRadius),
						s.Background(lightPalette.DirtyDot),
						s.BorderWidth(1),
						s.BorderStyle(s.Solid),
						s.BorderColor(ring),
					)
				}))
			})
		})

		// Reserve exact Weight(500) text width so active bold never widens the tab capsule.
		ui.Box().Style(s.NoShrink(true)).Children(func() {
			ui.Text(tab.Title).Style(
				s.FontSize(13),
				s.FontWeight(s.Weight(500)),
				s.NoWrap(true),
				s.Opacity(0),
			)
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Left(0),
				s.Align(s.Center),
			).Children(func() {
				ui.Text(tab.Title).Style(s.Dynamic(func() s.Attr {
					w := s.Weight(400)
					if isActive.Is(tab.ID) {
						w = s.Weight(500)
					}
					return s.Of(
						s.FontSize(13),
						s.FontWeight(w),
						s.NoWrap(true),
					)
				}))
			})
		})

		// Tab close button.
		ui.Box().Label("关闭 "+tab.Title).Role(ui.RoleButton).Style(
			s.Width(18),
			s.Height(18),
			s.Radius(4),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.TextColor(lightPalette.TextMuted),
			s.Hover(s.Background(lightPalette.BorderSubtle), s.TextColor(lightPalette.TextPrimary)),
		).OnClick(func() {
			a.RequestCloseTab(tab.ID)
		}).Children(func() {
			ui.Icon(iconClose).Style(s.Width(11), s.Height(11))
		})
	})
}
