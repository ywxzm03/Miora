package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
)

func sidebarView(a *app.App, vb *viewBridge) {
	bar := ui.Current().TitleBar()

	// Sync filtered file rows whenever SearchQuery changes via TextInput.
	ui.Watch(a.SearchQuery.Get, func(q, prev string) {
		if q != prev {
			a.SetSearchQuery(q)
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(lightPalette.SidebarBg),
	).Children(func() {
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

		// Symmetric sidebar header: [Switch Icon]  [文件 / 大纲]  [Search Icon].
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			h := float32(40)
			if b.Left == 0 {
				h = topBarHeight(b)
			}
			return s.Of(
				s.Width(s.Fill),
				s.Height(h),
				s.Padding(0, 12, 0, 12),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.NoShrink(true),
			)
		})).Children(func() {
			// Top-left panel switcher icon button (Files <-> Outline).
			ui.Box().Label("切换侧栏视图").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
				a.ToggleSidebarMode()
			}).Children(func() {
				ui.Show(func() bool { return a.SidebarMode.Get() == app.SidebarFiles }, func() {
					ui.Icon(iconSwitchToOutline).Style(
						s.Width(18),
						s.Height(18),
						s.TextColor(lightPalette.HeaderIcon),
					)
				}, func() {
					ui.Icon(iconSwitchToFiles).Style(
						s.Width(18),
						s.Height(18),
						s.TextColor(lightPalette.OutlineToggleIcon),
					)
				})
			})

			// Centered panel title ("文件" or "大纲").
			ui.Text(func() string {
				if a.SidebarMode.Get() == app.SidebarFiles {
					return "文件"
				}
				return "大纲"
			}).Style(
				s.FontSize(14.5),
				s.FontWeight(s.Weight(400)),
				s.TextColor(lightPalette.TextPrimary),
				s.NoWrap(true),
			)

			// Top-right search magnifying glass icon button.
			ui.Box().Label("搜索").Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
				a.ToggleSearchOpen()
			}).Children(func() {
				ui.Icon(iconSearch).Style(
					s.Width(18),
					s.Height(18),
					s.TextColor(lightPalette.HeaderIcon),
				)
			})
		})

		// Collapsible rounded search input bar.
		ui.Show(a.SearchOpen, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(2, 12, 8, 12), s.NoShrink(true)).Children(func() {
				ui.TextInput(a.SearchQuery).
					Placeholder("搜索...").
					Label("侧栏搜索").
					Style(
						s.Width(s.Fill),
						s.Radius(lightPalette.CardRadius),
						s.Background(lightPalette.HoverBg),
						s.FontSize(13),
					).Focus()
			})
		})

		// Main sidebar body: Files tree or Outline tree.
		ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return a.SidebarMode.Get() == app.SidebarFiles }, func() {
				fileTreeView(a)
			}, func() {
				outlineTreeView(a, vb)
			})
		})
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
