package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// workspaceEmptyView 在所有标签关闭时显示空画布。
func workspaceEmptyView() {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(0, 0, 36, 0),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		ui.Icon(iconBrandHash).Style(
			s.Width(52),
			s.Height(52),
			s.TextColor(appPalette.EmptyBrandMark),
		)
	})
}
