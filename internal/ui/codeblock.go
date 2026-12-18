package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
	"github.com/ywxzm03/Miora/internal/markdownview"

	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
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

	// 缩进代码块没有围栏行，只能在预览中本地切换语言
	localLang := ui.NewSignal(initialLang)
	selectLang := func(newLang string) {
		if onChangeLang != nil && onChangeLang(b.SourceLine(), newLang) {
			return
		}
		localLang.Set(newLang)
	}

	displayInit, _ := mdxmd.NormalizeCodeLanguage(initialLang)
	groupLabel := l10n.T("代码块")
	if displayInit != "" {
		groupLabel = l10n.F("代码块 %s", displayInit)
	}

	ui.Column().
		Role(ui.RoleGroup).
		Label(groupLabel).
		Focusable().
		FocusRing(false).
		Style(
			s.Width(s.Fill),
			s.Background(th.CodeBlockBackground),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(th.CodeBlockBorder),
			s.Radius(th.CodeBlockRadius),
			s.Overflow(s.Clip),
			s.LetterSpacing(0),
			s.Cursor(s.CursorDefault),
		).
		Children(func() {
			codeBlockHeaderView(b.Code, localLang, selectLang)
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

func codeBlockHeaderView(readCode func() string, currentLang *ui.Signal[string], onSelectLang func(string)) {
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
		s.Background(appPalette.CodeBlockHeaderBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.Hairline),
	).OnHover(copyHovered.Set).Children(func() {
		trigger := ui.Row().
			Role(ui.RoleButton).
			Label(l10n.T("切换代码块语言")).
			Focusable().
			FocusRing(false).
			Style(s.Dynamic(func() s.Attr {
				base := s.Of(
					s.Align(s.Center),
					s.Gap(3),
					s.Padding(3, 7),
					s.Radius(6),
					s.Cursor(s.CursorDefault),
					s.TextColor(appPalette.TextMuted),
					s.Hover(s.Background(appPalette.PillBg), s.TextColor(appPalette.TextPrimary)),
					s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.97)),
				)
				if pickerOpen.Get() {
					return s.Of(base, s.Background(appPalette.PillBg), s.TextColor(appPalette.TextPrimary))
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
					return l10n.T("纯文本")
				}
				return l10n.T(display)
			}).Style(
				s.FontSize(12),
				s.FontWeight(s.Weight(500)),
			).Unselectable()
			ui.Icon(iconChevronDown).Style(s.Width(11), s.Height(11))
		})

		codeLanguagePopover(trigger, pickerOpen, filter, currentLang, onSelectLang)

		ui.Spacer()

		ui.Row().
			Label(l10n.T("代码块右上角")).
			Style(
				s.Width(56),
				s.Height(32),
				s.Align(s.Center),
				s.Justify(s.End),
				s.NoShrink(true),
			).
			Children(func() {
				ui.Show(func() bool { return copyHovered.Get() || copied.Get() }, func() {
					ui.Box().
						Role(ui.RoleButton).
						Label(l10n.T("复制代码")).
						Tooltip(func() string {
							if copied.Get() {
								return l10n.T("已复制")
							}
							return l10n.T("复制代码")
						}).
						Focusable().
						FocusRing(false).
						Style(
							s.Width(26),
							s.Height(26),
							s.Radius(6),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorDefault),
							s.TextColor(appPalette.TextSecondary),
							s.Hover(s.Background(appPalette.PillBg), s.TextColor(appPalette.TextPrimary)),
							s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.94)),
							hoverRevealMotion,
						).
						OnClick(func() {
							c.WriteClipboard(readCode())
							copied.Set(true)
							if cancelCopy != nil {
								cancelCopy()
							}
							cancelCopy = c.After(2*time.Second, func() { copied.Set(false) })
						}).
						Children(func() {
							ui.Show(copied, func() {
								ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(appPalette.SuccessIcon))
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
			s.Radius(appPalette.PopoverRadius),
			s.Background(appPalette.SurfaceElevated),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.PopoverBorder),
			popoverElevation(),
			s.LetterSpacing(0),
		)

		initialHighlight := func(q string) int {
			opts := mdxmd.FilterCodeLanguages(q)
			if len(opts) == 0 {
				return -1
			}
			if strings.TrimSpace(q) != "" {
				return 0
			}
			return codeLanguageIndex(opts, canonicalPickerLangID(currentLang.Peek()))
		}
		highlighted := ui.NewSignal(initialHighlight(filter.Peek()))
		ui.Watch(filter.Get, func(q, prev string) {
			if q == prev {
				return
			}
			highlighted.Set(initialHighlight(q))
		})

		commit := func(choice mdxmd.CodeLanguageOption) {
			open.Set(false)
			filter.Set("")
			onSelect(choice.ID)
		}

		ui.TextInput(filter).
			Placeholder(l10n.T("搜索语言…")).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 {
					return false
				}
				opts := mdxmd.FilterCodeLanguages(filter.Peek())
				switch k.Key {
				case ui.KeyDown:
					if len(opts) > 0 {
						cur := highlighted.Peek()
						if cur < 0 {
							cur = 0
						} else if cur+1 < len(opts) {
							cur++
						}
						highlighted.Set(cur)
					}
					return true
				case ui.KeyUp:
					if len(opts) > 0 {
						cur := highlighted.Peek()
						if cur > 0 {
							cur--
						} else if cur < 0 {
							cur = 0
						}
						highlighted.Set(cur)
					}
					return true
				case ui.KeyEnter:
					if len(opts) == 0 {
						return true
					}
					idx := highlighted.Peek()
					if idx < 0 || idx >= len(opts) {
						idx = 0
					}
					commit(opts[idx])
					return true
				}
				return false
			}).
			Label(l10n.T("搜索代码语言")).
			Style(
				s.Width(s.Fill),
				s.Radius(6),
				s.Background(appPalette.HoverBg),
				s.TextColor(appPalette.TextPrimary),
				s.CaretColor(appPalette.TextPrimary),
				s.FontSize(12.5),
			).Focus()

		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.MaxHeight(220),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					opts := mdxmd.FilterCodeLanguages(filter.Get())
					activeID := canonicalPickerLangID(currentLang.Get())
					if len(opts) == 0 {
						ui.Box().Style(s.Width(s.Fill), s.Padding(10, 8), s.Align(s.Center)).Children(func() {
							ui.Text(l10n.T("无匹配语言")).Style(s.FontSize(12), s.TextColor(appPalette.TextMuted)).Unselectable()
						})
						return
					}
					for idx, opt := range opts {
						rowIdx := idx
						choice := opt
						selected := choice.ID == activeID
						choiceLabel := l10n.T(choice.Label)
						row := ui.Row().
							Role(ui.RoleOption).
							Label(l10n.F("选择语言 %s", choiceLabel)).
							Checked(func() bool { return highlighted.Get() == rowIdx }).
							Style(s.Dynamic(func() s.Attr {
								base := s.Of(
									s.Width(s.Fill),
									s.Height(28),
									s.Padding(0, 8),
									s.Radius(6),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(appPalette.HoverBg)),
								)
								if highlighted.Get() == rowIdx {
									return s.Of(base, s.Background(appPalette.PillBg))
								}
								return base
							})).
							OnClick(func() {
								commit(choice)
							})
						row.Children(func() {
							ui.Text(choiceLabel).Style(s.Dynamic(func() s.Attr {
								weight := s.Weight(400)
								color := appPalette.TextSecondary
								if selected {
									weight = s.Weight(600)
									color = appPalette.TextPrimary
								} else if highlighted.Get() == rowIdx {
									weight = s.Weight(500)
									color = appPalette.TextPrimary
								}
								return s.Of(
									s.FontSize(12.5),
									s.FontWeight(weight),
									s.TextColor(color),
								)
							})).Unselectable()
							if selected {
								ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(appPalette.TextPrimary))
							}
						})
						if rowIdx == highlighted.Peek() {
							row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						}
						ui.Watch(highlighted.Get, func(cur, _ int) {
							if cur == rowIdx {
								row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
							}
						})
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
}

func codeLanguageIndex(opts []mdxmd.CodeLanguageOption, activeID string) int {
	for i, opt := range opts {
		if opt.ID == activeID {
			return i
		}
	}
	return 0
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

// fallbackCodeBodyView 用同一套 tokenizer 渲染别名或本地切换后的代码。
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
