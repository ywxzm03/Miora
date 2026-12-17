package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// workspaceEmptyView 在所有标签关闭时显示空画布与 Miora 水印。
func workspaceEmptyView() {
	c := ui.Current()
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(0, 0, 36, 0),
		s.Background(appPalette.EditorBg),
	).Children(func() {
		ui.Image(func() ui.ImageSource {
			return brandWatermarkBitmap(c.Theme().Dark)
		}).Fit(ui.Contain).Style(
			s.Width(84),
			s.Height(84),
		)
	})
}
