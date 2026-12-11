package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/workspace"
)

func fileTreeView(a *app.App) {
	isActive := ui.NewSelector(a.ActiveTabID)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Truncation notice when bounded workspace scan hit the 20k entry cap during search.
		ui.Show(func() bool { return a.ScanTruncated.Get() && a.SearchQuery.Get() != "" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(4, 14)).Children(func() {
				ui.Text("文件过多，仅索引前 20,000 项").Style(
					s.FontSize(11),
					s.TextColor(lightPalette.TextMuted),
				)
			})
		})

		ui.Show(func() bool { return len(a.FileRows.Get()) == 0 }, func() {
			sidebarEmptyNotice(func() string {
				if a.SearchQuery.Get() != "" {
					return "无匹配结果"
				}
				return "暂无文件"
			})
		}, func() {
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.Padding(6, 10, 16, 12),
			).Children(func() {
				ui.For(a.FileRows, func(r workspace.FileTreeRow) string { return r.Path }, func(row workspace.FileTreeRow) {
					fileRowView(a, row, isActive)
				})
			})
		})
	})
}

func fileRowView(a *app.App, row workspace.FileTreeRow, isActive *ui.Selector[string]) {
	if row.IsDir {
		el := ui.Row().Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Align(s.Center),
		)
		if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, row.Expanded && row.HasChildren, fileGuideSpec, lightPalette.GuideLine); draw != nil {
			el.Draw(draw)
		}
		el.Children(func() {
			if row.Depth > 0 {
				ui.Box().Style(s.Width(float32(row.Depth)*fileGuideSpec.indent), s.Height(1), s.NoShrink(true))
			}
			ui.Row().Role(ui.RoleButton).Label(row.Name).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(32),
				s.Padding(0, 10, 0, 0),
				s.Align(s.Center),
				s.Radius(lightPalette.PillRadius),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(lightPalette.HoverBg)),
			).OnClick(func() {
				a.ToggleDir(row.Path)
			}).Children(func() {
				// 16px chevron container centers the chevron directly at railOffset=8 above child guide rails.
				ui.Box().Style(
					s.Width(16),
					s.Height(16),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					if !row.HasChildren {
						return
					}
					if row.Expanded {
						ui.Icon(iconChevronDown).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
					} else {
						ui.Icon(iconChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(lightPalette.Chevron))
					}
				})
				ui.Box().Style(s.Width(4), s.Height(1), s.NoShrink(true))
				ui.Icon(iconFolder).Style(s.Width(19), s.Height(19), s.TextColor(lightPalette.FolderIcon), s.NoShrink(true))
				ui.Box().Style(s.Width(7), s.Height(1), s.NoShrink(true))
				ui.Text(row.Name).Style(
					s.FontSize(14),
					s.FontWeight(s.Weight(400)),
					s.TextColor(lightPalette.TextSecondary),
					s.SingleLine(true),
					s.Ellipsis("..."),
					s.Grow(1),
					s.MinWidth(0),
				)
			})
		})
		return
	}

	// File row aligned with tab bar visual hierarchy:
	// 1) Active tab: soft rounded capsule (#EEEEF0) + crisp dark (#2C2C31, Weight 500) icon & text
	// 2) Unselected: transparent bg + uniform secondary dark (#55555B, Weight 400) icon & text
	el := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(38),
		s.Align(s.Center),
	)
	if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, false, fileGuideSpec, lightPalette.GuideLine); draw != nil {
		el.Draw(draw)
	}
	el.Children(func() {
		if row.Depth > 0 {
			ui.Box().Style(s.Width(float32(row.Depth)*fileGuideSpec.indent), s.Height(1), s.NoShrink(true))
		}
		ui.Row().Role(ui.RoleButton).Label(row.Name).Style(s.Dynamic(func() s.Attr {
			base := s.Of(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(34),
				s.Padding(0, 14, 0, 11),
				s.Gap(9),
				s.Align(s.Center),
				s.Radius(lightPalette.PillRadius),
				s.Cursor(s.CursorPointer),
			)
			if isActive.Is(row.Path) {
				return s.Of(base, s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary))
			}
			return s.Of(base, s.TextColor(lightPalette.TextSecondary), s.Hover(s.Background(lightPalette.HoverBg)))
		})).OnClick(func() {
			a.OpenFile(row.Path)
		}).Children(func() {
			ui.Icon(iconDoc).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			ui.Text(row.Name).Style(s.Dynamic(func() s.Attr {
				w := s.Weight(400)
				if isActive.Is(row.Path) {
					w = s.Weight(500)
				}
				return s.Of(
					s.FontSize(14),
					s.FontWeight(w),
					s.SingleLine(true),
					s.Ellipsis("..."),
					s.Grow(1),
					s.MinWidth(0),
				)
			}))
		})
	})
}
