package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func rightHeaderView(a *app.App, vb *viewBridge) {
	bar := ui.Current().TitleBar()
	isActive := ui.NewSelector(a.ActiveTabID)

	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		leftPad := float32(16)
		if !a.SidebarOpen.Get() {
			if b.Left > 0 {
				leftPad = b.Left + 14
			} else {
				leftPad = 12
			}
		}
		rightPad := max(b.Right, 8) + 8
		return s.Of(
			s.Width(s.Fill),
			s.Height(topBarHeight(b)),
			s.Padding(0, rightPad, 0, leftPad),
			s.Gap(8),
			s.Align(s.Center),
			s.NoShrink(true),
			s.Background(lightPalette.EditorBg),
		)
	})).Children(func() {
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

		// Fixed top-right icon buttons: shown only when a document is active.
		ui.Show(func() bool { return a.ActiveTabID.Get() != "" }, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				// Immersive mode toggle icon (placed to the left of the mode toggle icon).
				immersiveToggleButton(a, vb)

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

				// In-place sidebar toggle button (consistent hollow icon in both open and collapsed states).
				ui.Box().Label("切换侧边栏").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
					a.ToggleSidebarOpen()
				}).Children(func() {
					ui.Icon(iconSidebarToggle).Style(s.Width(17), s.Height(17))
				})
			})
		})
	})
}

func immersiveToggleButton(a *app.App, vb *viewBridge) {
	ui.Box().Label("切换沉浸模式").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
		if !a.ImmersiveMode.Peek() {
			vb.suppressImmersiveHover = true
		}
		a.ToggleImmersiveMode()
	}).Children(func() {
		ui.Show(a.ImmersiveMode, func() {
			ui.Icon(iconImmersiveExit).Style(s.Width(17), s.Height(17))
		}, func() {
			ui.Icon(iconImmersiveEnter).Style(s.Width(17), s.Height(17))
		})
	})
}

// immersiveTopBarView keeps a clean draggable titlebar strip in immersive mode so article content
// clears window controls on both macOS and Windows; all tabs and icons stay hidden at rest, while
// hovering the top strip after leaving it reveals the exit-immersive icon for pointer-only exit.
func immersiveTopBarView(a *app.App, vb *viewBridge) {
	bar := ui.Current().TitleBar()
	hovered := ui.NewSignal(false)
	ui.OnCleanup(func() {
		vb.suppressImmersiveHover = false
	})

	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		rightPad := max(b.Right, 8) + 8
		return s.Of(
			s.Width(s.Fill),
			s.Height(topBarHeight(b)),
			s.Padding(0, rightPad, 0, 16),
			s.Align(s.Center),
			s.Justify(s.End),
			s.NoShrink(true),
			s.Background(lightPalette.EditorBg),
		)
	})).OnHover(func(in bool) {
		if !in {
			vb.suppressImmersiveHover = false
			hovered.Set(false)
			return
		}
		if vb.suppressImmersiveHover {
			return
		}
		hovered.Set(true)
	}).Children(func() {
		ui.Show(hovered, func() {
			immersiveToggleButton(a, vb)
		})
	})
}

func tabItemView(a *app.App, tab *app.Tab, isActive *ui.Selector[string]) {
	ui.Row().Role(ui.RoleTab).Label("标签 " + tab.Title).Style(s.Dynamic(func() s.Attr {
		base := s.Of(
			s.Height(30),
			s.Padding(0, 8, 0, 10),
			s.Gap(6),
			s.Align(s.Center),
			s.Radius(lightPalette.CardRadius),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
		)
		if isActive.Is(tab.ID) {
			return s.Of(base, s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary))
		}
		return s.Of(base, s.TextColor(lightPalette.TextSecondary), s.Hover(s.Background(lightPalette.HoverBg)))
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
						ring = lightPalette.PillBg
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
