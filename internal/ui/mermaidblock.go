package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/ywxzm03/Miora/internal/markdownview"

	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/media"
)

func mermaidBlockView(b *markdown.CodeBlockView, mermaidRenderer *media.MermaidRenderer, th *markdown.Theme) {
	ui.Column().
		Role(ui.RoleGroup).
		Label(l10n.T("Mermaid 图表")).
		Style(
			s.Width(s.Fill),
			s.Background(appPalette.EditorBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
			s.Radius(th.CodeBlockRadius),
			s.Overflow(s.Clip),
			s.LetterSpacing(0),
		).
		Children(func() {
			ui.Dynamic(func() {
				mermaidDiagramContent(mermaidRenderer, th, b.Code())
			})
		})
}

func mermaidDiagramContent(mermaidRenderer *media.MermaidRenderer, th *markdown.Theme, src string) {
	dark := ui.Current().Theme().Dark
	svg, err := mermaidRenderer.RenderSVGForTheme(src, dark)
	if err != nil {
		renderMermaidError(th, src, err)
		return
	}
	w, h := svg.Size()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(12, 0),
	).Children(func() {
		ui.Box().Style(
			s.MaxWidth(s.Percent(100)),
			s.Overflow(s.ScrollX),
			s.Padding(0, 16),
		).Children(func() {
			imgStyle := s.Of(s.NoShrink(true))
			if w > 0 && h > 0 {
				imgStyle = s.Of(imgStyle, s.Width(w), s.Height(h))
			}
			ui.Image(svg).
				Fit(ui.Contain).
				Label(l10n.T("Mermaid 图表")).
				Style(imgStyle)
		})
	})
}

func renderMermaidError(th *markdown.Theme, src string, err error) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 12),
			s.Background(appPalette.DangerBg),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.DangerBorder),
		).Children(func() {
			ui.Text(l10n.F("Mermaid 渲染失败：%v", err)).Style(
				s.FontSize(12.5),
				s.TextColor(appPalette.DangerText),
			)
		})
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Background(th.CodeBlockBackground),
			s.Overflow(s.ScrollX),
		).Children(func() {
			ui.Text(strings.TrimRight(src, "\n")).Style(
				s.Font(th.CodeFont),
				s.FontSize(th.FontSize*th.CodeSize),
				s.LineHeight(th.CodeLineHeight),
				s.TextColor(th.CodeColors.Text),
				s.NoWrap(true),
			)
		})
	})
}
