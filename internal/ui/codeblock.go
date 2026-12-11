package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"

	mdxmd "mdx/internal/markdown"
)

func codeBlockView(b *markdown.CodeBlockView, th *markdown.Theme) {
	displayLang, syntaxName := mdxmd.NormalizeCodeLanguage(b.Language)
	nativeLang := syntax.LanguageNamed(b.Language)
	resolvedLang := nativeLang
	if resolvedLang == nil && syntaxName != "" {
		resolvedLang = syntax.LanguageNamed(syntaxName)
	}
	if resolvedLang != nil && resolvedLang.TabSize > 0 {
		b.TabSize = float32(resolvedLang.TabSize)
	}

	label := "代码块"
	if displayLang != "" {
		label = "代码块 " + displayLang
	}

	ui.Column().
		Role(ui.RoleGroup).
		Label(label).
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
			codeBlockHeaderView(b, displayLang)
			if nativeLang == nil && resolvedLang != nil && resolvedLang.Tokenizer != nil {
				fallbackCodeBodyView(b, th, resolvedLang.Tokenizer)
				return
			}
			b.Body()
		})
}

func codeBlockHeaderView(b *markdown.CodeBlockView, displayLang string) {
	c := ui.Current()
	copied := ui.NewSignal(false)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(5, 10, 5, 14),
		s.Background(lightPalette.CodeBlockHeaderBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderStyle(s.Solid),
		s.BorderColor(lightPalette.BorderSubtle),
	).Children(func() {
		if displayLang != "" {
			ui.Text(displayLang).Style(
				s.FontSize(12),
				s.FontWeight(s.Weight(500)),
				s.TextColor(lightPalette.TextMuted),
			).Unselectable()
		}
		ui.Spacer()
		ui.Row().
			Role(ui.RoleButton).
			Label("复制代码").
			Focusable().
			Style(
				s.Align(s.Center),
				s.Gap(4),
				s.Padding(3, 8),
				s.Radius(6),
				s.Cursor(s.CursorPointer),
				s.FontSize(12),
				s.TextColor(lightPalette.TextMuted),
				s.Hover(s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary)),
			).
			OnClick(func() {
				c.WriteClipboard(b.Code())
				copied.Set(true)
				if cancel != nil {
					cancel()
				}
				cancel = c.After(2*time.Second, func() { copied.Set(false) })
			}).
			Children(func() {
				ui.Show(copied, func() {
					ui.Icon(iconCheck).Style(s.Width(13), s.Height(13))
				}, func() {
					ui.Icon(iconCopy).Style(s.Width(13), s.Height(13))
				})
				ui.Text(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制"
				}).Unselectable()
			})
	})
}

// fallbackCodeBodyView highlights languages whose raw fence token needed alias/prefix normalization
// (e.g. "language-python", "go{1,3}", "powershell") using the same mygo syntax tokenizer and CodeColors.
func fallbackCodeBodyView(b *markdown.CodeBlockView, th *markdown.Theme, tok syntax.Tokenizer) {
	pad := th.FontSize * th.CodeBlockPadding
	tabSize := b.TabSize
	if tabSize <= 0 {
		tabSize = 4
	}
	ui.Column().Style(
		s.Font(th.CodeFont),
		s.FontSize(th.FontSize*th.CodeSize),
		s.LineHeight(th.CodeLineHeight),
		s.TabSize(tabSize),
		s.Overflow(s.ScrollX),
	).Children(func() {
		ui.Column().Style(
			s.Padding(th.FontSize*0.25, pad, pad, pad),
			s.NoShrink(true),
			s.Align(s.Start),
		).Children(func() {
			ui.Spans(func() []ui.Span {
				return highlightCodeSpans(b.Code(), tok, th.CodeColors)
			}).Style(s.NoWrap(true))
		})
	})
}

func highlightCodeSpans(code string, tok syntax.Tokenizer, cc *markdown.CodeColors) []ui.Span {
	trimmed := strings.TrimSuffix(code, "\n")
	if trimmed == "" {
		return []ui.Span{{Text: " ", Style: s.TextColor(cc.Text)}}
	}
	lines := strings.Split(trimmed, "\n")
	spans := make([]ui.Span, 0, len(lines)*4)
	var state uint64
	var toks []syntax.Token
	for i, line := range lines {
		if i > 0 {
			spans = append(spans, ui.Span{Text: "\n"})
		}
		toks, state = tok.Tokenize(line, state, toks[:0])
		start := 0
		for _, t := range toks {
			end := min(t.End, len(line))
			if end > start {
				col := cc.Tokens[t.Kind].Color
				if !col.IsSet() {
					col = cc.Text
				}
				st := s.TextColor(col)
				if ts := cc.Tokens[t.Kind]; ts.Bold {
					st = s.Of(st, s.FontWeight(s.Semibold))
				} else if ts.Italic {
					st = s.Of(st, s.Italic(true))
				}
				spans = append(spans, ui.Span{Text: line[start:end], Style: st})
			}
			start = max(start, end)
		}
		if start < len(line) {
			spans = append(spans, ui.Span{Text: line[start:], Style: s.TextColor(cc.Text)})
		}
	}
	return spans
}
