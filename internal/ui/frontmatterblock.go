package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

func frontmatterBlockView(format, body string, th *markdown.Theme) {
	open := ui.NewSignal(false)
	title := "Front Matter"
	if f := strings.ToUpper(strings.TrimSpace(format)); f != "" {
		title = f + " Front Matter"
	}

	var tok syntax.Tokenizer
	if lang := syntax.LanguageNamed(format); lang != nil {
		tok = lang.Tokenizer
	}
	spans := highlightCodeSpans(strings.TrimRight(body, "\n"), tok, th.CodeColors)

	ui.Column().
		Role(ui.RoleGroup).
		Label(title).
		Style(
			s.Width(s.Fill),
			s.Background(th.CodeBlockBackground),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(th.CodeBlockBorder),
			s.Radius(th.CodeBlockRadius),
			s.Overflow(s.Clip),
			s.LetterSpacing(0),
		).
		Children(func() {
			ui.Row().
				Role(ui.RoleDisclosure).
				Label(title).
				Expanded(open).
				Focusable().
				Style(
					s.Width(s.Fill),
					s.Padding(8, 12),
					s.Gap(8),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(lightPalette.HoverBg)),
				).
				OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
				Children(func() {
					disclosureChevron(open, lightPalette.TextMuted)
					ui.Text(title).Style(
						s.FontSize(12.5),
						s.FontWeight(s.Weight(500)),
						s.TextColor(lightPalette.TextSecondary),
					).Unselectable()
				})

			ui.Show(open, func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Overflow(s.ScrollX),
					s.Padding(10, 14),
					s.BorderWidth(1, 0, 0, 0),
					s.BorderStyle(s.Solid),
					s.BorderColor(th.CodeBlockBorder),
				).Children(func() {
					ui.Spans(spans).Style(
						s.Font(th.CodeFont),
						s.FontSize(th.FontSize*th.CodeSize),
						s.LineHeight(th.CodeLineHeight),
						s.TextColor(th.CodeColors.Text),
						s.NoWrap(true),
					)
				})
			})
		})
}

func disclosureChevron(open *ui.Signal[bool], color s.Color) {
	ui.Icon(iconChevronRight).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(color), s.Rotate(func() float32 {
		if open.Get() {
			return 90
		}
		return 0
	}))
}
