package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/markdownview"
)

var (
	disclosurePanelTransition = &ui.Transition{
		Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 170 * time.Millisecond,
		ExitEase:     ui.EaseOut,
	}
	disclosurePanelMotion = s.Of(
		ui.Animate(disclosurePanelTransition),
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	)
	disclosureChevronTransition = &ui.Transition{
		Pose:      true,
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
	}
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
			s.Radius(appPalette.CardRadius),
			s.Overflow(s.Clip),
			s.LetterSpacing(0),
			s.Cursor(s.CursorDefault),
		).
		Children(func() {
			ui.Row().
				Role(ui.RoleDisclosure).
				Label(title).
				Expanded(open).
				Focusable().
				FocusRing(false).
				Style(
					s.Width(s.Fill),
					s.Padding(5, 11),
					s.Gap(6),
					s.Align(s.Center),
					s.Cursor(s.CursorDefault),
					s.Hover(s.Background(appPalette.HoverBg)),
				).
				OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
				Children(func() {
					disclosureChevron(open, appPalette.TextSecondary)
					ui.Text(title).Style(
						s.FontSize(th.FontSize*0.84),
						s.LineHeight(1.35),
						s.FontWeight(s.Weight(500)),
						s.TextColor(appPalette.TextSecondary),
					).Unselectable()
				})

			ui.Show(open, func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.NoShrink(true),
					s.Overflow(s.Clip),
					disclosurePanelMotion,
				).Children(func() {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Overflow(s.ScrollX),
						s.Padding(8, 12),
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
		})
}

func disclosureChevron(open *ui.Signal[bool], color s.Color) {
	ui.Icon(icons.ChevronRight).Style(
		s.Width(13),
		s.Height(13),
		s.NoShrink(true),
		s.TextColor(color),
		ui.Animate(disclosureChevronTransition),
		s.Rotate(func() float32 {
			if open.Get() {
				return 90
			}
			return 0
		}),
	)
}
