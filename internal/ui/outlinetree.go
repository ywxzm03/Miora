package ui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
)

func outlineTreeView(a *app.App, vb *viewBridge) {
	ui.DynamicOn(a.ActiveTabID.Get, func(tabID string) {
		tab := a.TabByID(tabID)
		if tab == nil {
			sidebarEmptyNotice(func() string { return "暂无大纲" })
			return
		}

		rowsMemo := ui.NewMemoFunc(func() []mdxmd.OutlineRow {
			idx := tab.Outline.Get()
			q := a.SearchQuery.Get()
			return mdxmd.FilterOutlineRows(idx.Items, q)
		}, nil)

		isActive := ui.NewSelector(tab.ActiveHeading)

		ui.Show(func() bool { return len(rowsMemo.Get()) == 0 }, func() {
			sidebarEmptyNotice(func() string {
				if a.SearchQuery.Get() != "" {
					return "无匹配结果"
				}
				return "暂无大纲"
			})
		}, func() {
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(6, 10, 16, 12),
			).Children(func() {
				ui.For(rowsMemo, func(r mdxmd.OutlineRow) string {
					return strconv.Itoa(r.Item.Ordinal) + ":" + r.Item.Text
				}, func(row mdxmd.OutlineRow) {
					outlineRowView(a, vb, row, isActive)
				})
			})
		})
	})
}

func outlineRowView(a *app.App, vb *viewBridge, row mdxmd.OutlineRow, isActive *ui.Selector[int]) {
	ord := row.Item.Ordinal
	el := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(36),
		s.Align(s.Center),
	)
	if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, row.HasChildren, outlineGuideSpec, lightPalette.GuideLine); draw != nil {
		el.Draw(draw)
	}
	el.Children(func() {
		if row.Depth > 0 {
			ui.Box().Style(s.Width(float32(row.Depth)*outlineGuideSpec.indent), s.Height(1), s.NoShrink(true))
		}
		ui.Row().Role(ui.RoleButton).Label(row.Item.Text).Style(s.Dynamic(func() s.Attr {
			base := s.Of(
				s.Grow(1),
				s.MinWidth(0),
				s.Height(32),
				s.Padding(0, 14, 0, 10),
				s.Align(s.Center),
				s.Radius(lightPalette.PillRadius),
				s.Cursor(s.CursorPointer),
			)
			if isActive.Is(ord) {
				return s.Of(base, s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary))
			}
			return s.Of(base, s.TextColor(lightPalette.TextSecondary), s.Hover(s.Background(lightPalette.HoverBg)))
		})).OnClick(func() {
			vb.jumpOutline(a, ord)
		}).Children(func() {
			ui.Text(row.Item.Text).Style(s.Dynamic(func() s.Attr {
				w := s.Weight(400)
				if isActive.Is(ord) {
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
