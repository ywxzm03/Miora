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

func codeBlockView(b *markdown.CodeBlockView, th *markdown.Theme, onChangeLang func(sourceLine int, newLang string) bool) {
	initialLang := b.Language
	nativeLang := syntax.LanguageNamed(initialLang)
	if initialLang != "" {
		_, synName := mdxmd.NormalizeCodeLanguage(initialLang)
		if resolved := resolveSyntaxLanguage(initialLang, synName); resolved != nil && resolved.TabSize > 0 {
			b.TabSize = float32(resolved.TabSize)
		}
	}

	// localLang supports live preview switching for unfenced indented code blocks whose source has no fence line.
	localLang := ui.NewSignal(initialLang)
	selectLang := func(newLang string) {
		if onChangeLang(b.SourceLine(), newLang) {
			return
		}
		localLang.Set(newLang)
	}

	displayInit, _ := mdxmd.NormalizeCodeLanguage(initialLang)
	groupLabel := "代码块"
	if displayInit != "" {
		groupLabel = "代码块 " + displayInit
	}

	ui.Column().
		Role(ui.RoleGroup).
		Label(groupLabel).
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
			codeBlockHeaderView(b, localLang, selectLang)
			ui.DynamicOn(localLang.Get, func(rawLang string) {
				_, synName := mdxmd.NormalizeCodeLanguage(rawLang)
				resolved := resolveSyntaxLanguage(rawLang, synName)
				if rawLang == initialLang && (resolved == nativeLang || resolved == nil || resolved.Tokenizer == nil) {
					b.Body()
					return
				}
				var tok syntax.Tokenizer
				tabSize := b.TabSize
				if resolved != nil {
					tok = resolved.Tokenizer
					if resolved.TabSize > 0 {
						tabSize = float32(resolved.TabSize)
					}
				}
				fallbackCodeBodyView(b, th, tok, tabSize)
			})
		})
}

func resolveSyntaxLanguage(raw, normalized string) *syntax.Language {
	display, _ := mdxmd.NormalizeCodeLanguage(raw)
	if tok := mdxmd.PreviewCodeTokenizer(display); tok != nil {
		return &syntax.Language{Tokenizer: tok}
	}
	if l := syntax.LanguageNamed(raw); l != nil {
		return l
	}
	if normalized != "" {
		return syntax.LanguageNamed(normalized)
	}
	return nil
}

func codeBlockHeaderView(b *markdown.CodeBlockView, currentLang *ui.Signal[string], onSelectLang func(string)) {
	c := ui.Current()
	pickerOpen := ui.NewSignal(false)
	filter := ui.NewSignal("")
	copyHovered := ui.NewSignal(false)
	copied := ui.NewSignal(false)
	var cancelCopy func()
	ui.OnCleanup(func() {
		if cancelCopy != nil {
			cancelCopy()
		}
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(32),
		s.Align(s.Center),
		s.Padding(0, 6, 0, 10),
		s.Background(lightPalette.CodeBlockHeaderBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderStyle(s.Solid),
		s.BorderColor(lightPalette.BorderSubtle),
	).Children(func() {
		// Top-left clickable language selector.
		trigger := ui.Row().
			Role(ui.RoleButton).
			Label("切换代码块语言").
			Focusable().
			Style(s.Dynamic(func() s.Attr {
				base := s.Of(
					s.Align(s.Center),
					s.Gap(3),
					s.Padding(3, 7),
					s.Radius(6),
					s.Cursor(s.CursorPointer),
					s.TextColor(lightPalette.TextMuted),
					s.Hover(s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary)),
				)
				if pickerOpen.Get() {
					return s.Of(base, s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary))
				}
				return base
			})).
			OnClick(func() {
				next := !pickerOpen.Peek()
				if next {
					filter.Set("")
				}
				pickerOpen.Set(next)
			})

		trigger.Children(func() {
			ui.Text(func() string {
				display, _ := mdxmd.NormalizeCodeLanguage(currentLang.Get())
				if display == "" {
					return "纯文本"
				}
				return display
			}).Style(
				s.FontSize(12),
				s.FontWeight(s.Weight(500)),
			).Unselectable()
			ui.Icon(iconChevronDown).Style(s.Width(11), s.Height(11))
		})

		codeLanguagePopover(trigger, pickerOpen, filter, currentLang, onSelectLang)

		ui.Spacer()

		// Top-right hover hotzone: copy icon appears only when pointer hovers the top-right corner.
		ui.Row().
			Label("代码块右上角").
			Style(
				s.Width(56),
				s.Height(32),
				s.Align(s.Center),
				s.Justify(s.End),
				s.NoShrink(true),
			).
			OnHover(func(in bool) {
				copyHovered.Set(in)
			}).
			Children(func() {
				ui.Show(func() bool { return copyHovered.Get() || copied.Get() }, func() {
					ui.Box().
						Role(ui.RoleButton).
						Label("复制代码").
						Tooltip(func() string {
							if copied.Get() {
								return "已复制"
							}
							return "复制代码"
						}).
						Focusable().
						Style(
							s.Width(26),
							s.Height(26),
							s.Radius(6),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.TextColor(lightPalette.TextSecondary),
							s.Hover(s.Background(lightPalette.PillBg), s.TextColor(lightPalette.TextPrimary)),
						).
						OnClick(func() {
							c.WriteClipboard(b.Code())
							copied.Set(true)
							if cancelCopy != nil {
								cancelCopy()
							}
							cancelCopy = c.After(2*time.Second, func() { copied.Set(false) })
						}).
						Children(func() {
							ui.Show(copied, func() {
								ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#16A34A")))
							}, func() {
								ui.Icon(iconCopy).Style(s.Width(14), s.Height(14))
							})
						})
				})
			})
	})
}

func codeLanguagePopover(
	anchor ui.Element,
	open *ui.Signal[bool],
	filter *ui.Signal[string],
	currentLang *ui.Signal[string],
	onSelect func(string),
) {
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Style(
			s.Width(176),
			s.Padding(6),
			s.Gap(4),
			s.Radius(10),
			s.Background(lightPalette.EditorBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(lightPalette.BorderSubtle),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.10)}),
			s.LetterSpacing(0),
		)

		ui.TextInput(filter).
			Placeholder("搜索语言…").
			Label("搜索代码语言").
			Style(
				s.Width(s.Fill),
				s.Radius(6),
				s.Background(lightPalette.HoverBg),
				s.TextColor(lightPalette.TextPrimary),
				s.FontSize(12.5),
			).Focus()

		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.MaxHeight(220),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					q := filter.Get()
					activeID := canonicalPickerLangID(currentLang.Get())
					matched := 0
					for _, opt := range mdxmd.CodeLanguages() {
						if !opt.MatchesFilter(q) {
							continue
						}
						matched++
						choice := opt
						selected := choice.ID == activeID
						rowStyle := s.Of(
							s.Width(s.Fill),
							s.Height(28),
							s.Padding(0, 8),
							s.Radius(6),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(lightPalette.HoverBg)),
						)
						textWeight := s.Weight(400)
						textColor := lightPalette.TextSecondary
						if selected {
							rowStyle = s.Of(rowStyle, s.Background(lightPalette.PillBg))
							textWeight = s.Weight(600)
							textColor = lightPalette.TextPrimary
						}
						ui.Row().
							Role(ui.RoleOption).
							Label("选择语言 " + choice.Label).
							Style(rowStyle).
							OnClick(func() {
								open.Set(false)
								filter.Set("")
								onSelect(choice.ID)
							}).
							Children(func() {
								ui.Text(choice.Label).Style(
									s.FontSize(12.5),
									s.FontWeight(textWeight),
									s.TextColor(textColor),
								).Unselectable()
								if selected {
									ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(lightPalette.TextPrimary))
								}
							})
					}
					if matched == 0 {
						ui.Box().Style(s.Width(s.Fill), s.Padding(10, 8), s.Align(s.Center)).Children(func() {
							ui.Text("无匹配语言").Style(s.FontSize(12), s.TextColor(lightPalette.TextMuted)).Unselectable()
						})
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
}

func canonicalPickerLangID(raw string) string {
	_, syn := mdxmd.NormalizeCodeLanguage(raw)
	if syn == "" {
		return ""
	}
	if l := syntax.LanguageNamed(syn); l != nil {
		name := strings.ToLower(l.Name)
		if name == "shell" {
			return "bash"
		}
		return name
	}
	return syn
}

// fallbackCodeBodyView renders code when the language was normalized via alias or switched live
// for an unfenced indented block, using the same syntax tokenizer and CodeColors as mygo's default body.
func fallbackCodeBodyView(b *markdown.CodeBlockView, th *markdown.Theme, tok syntax.Tokenizer, tabSize float32) {
	pad := th.FontSize * th.CodeBlockPadding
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
		if tok == nil {
			spans = append(spans, ui.Span{Text: line, Style: s.TextColor(cc.Text)})
			continue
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
