package ui

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

const (
	outlineRowHeight  = 30
	outlinePillHeight = 28
)

var outlinePillSlide = ui.Animate(&ui.Transition{
	Position:  true,
	Width:     true,
	Animation: workspaceMotion,
})

func outlineTreeView(a *app.App, vb *viewBridge) {
	ui.DynamicOn(a.ActiveTabID.Get, func(tabID string) {
		tab := a.TabByID(tabID)
		if tab == nil {
			sidebarEmptyNotice(func() string { return l10n.T("暂无大纲") })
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
					return l10n.T("无匹配结果")
				}
				return l10n.T("暂无大纲")
			})
		}, func() {
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(4, 8, 14, 10),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					outlineSelectionPill(tab, rowsMemo.Get)
					ui.For(rowsMemo, func(r mdxmd.OutlineRow) string {
						return strconv.Itoa(r.Item.Ordinal) + ":" + r.Item.Text
					}, func(row mdxmd.OutlineRow) {
						outlineRowView(a, vb, row, isActive)
					})
				})
			})
		})
	})
}

// outlineSelectionPill 在大纲行背后用同一个胶囊跟随选中项
func outlineSelectionPill(tab *app.Tab, rows func() []mdxmd.OutlineRow) {
	type position struct{ index, depth int }
	selected := ui.NewMemoFunc(func() position {
		ord := tab.ActiveHeading.Get()
		for i, row := range rows() {
			if row.Item.Ordinal == ord {
				return position{index: i, depth: row.Depth}
			}
		}
		return position{index: -1}
	}, nil)
	ui.Show(func() bool { return selected.Get().index >= 0 }, func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute),
			s.Top(func() float32 {
				return float32(selected.Get().index*outlineRowHeight + (outlineRowHeight-outlinePillHeight)/2)
			}),
			s.Left(func() float32 { return float32(selected.Get().depth) * outlineGuideSpec.indent }),
			s.Right(0),
			s.Height(outlinePillHeight),
			s.Radius(appPalette.RowRadius),
			s.Background(appPalette.SelectionBg),
			outlinePillSlide,
		)
	})
}

func outlineRowView(a *app.App, vb *viewBridge, row mdxmd.OutlineRow, isActive *ui.Selector[int]) {
	ord := row.Item.Ordinal
	el := ui.Row().Style(
		s.Width(s.Fill),
		s.Height(outlineRowHeight),
		s.Align(s.Center),
	)
	if draw := treeGuideDrawer(row.Depth, row.Guides, row.IsLast, row.HasChildren, outlineGuideSpec, appPalette.GuideLine); draw != nil {
		el.Draw(draw)
	}
	el.Children(func() {
		treeRowIndent(row.Depth, outlineGuideSpec.indent)
		base := s.Of(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(outlinePillHeight),
			s.Padding(0, 10, 0, 9),
			s.Align(s.Center),
			s.Radius(appPalette.RowRadius),
			s.Cursor(s.CursorPointer),
		)
		ui.Row().Role(ui.RoleButton).Label(row.Item.Text).AccessSelected(func() bool {
			return isActive.Is(ord)
		}).Style(s.Dynamic(func() s.Attr {
			if isActive.Is(ord) {
				return s.Of(base, s.TextColor(appPalette.TextPrimary))
			}
			return s.Of(base, selectionHoverBackground, selectionPressBackground, s.TextColor(appPalette.SidebarText))
		})).OnClick(func() {
			vb.jumpOutline(a, ord)
		}).Children(func() {
			ui.Text(row.Item.Text).Style(s.Dynamic(func() s.Attr {
				return selectableRowTextStyle(isActive.Is(ord))
			}))
		})
	})
}
