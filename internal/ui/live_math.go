package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

type liveSourcePopoverSpec struct {
	title          string
	fieldLabel     string
	place          ui.Placement
	matchAnchor    bool
	autoFocusField bool
	initialCaret   int
}

func (l *liveReader) insertMathBlock() {
	l.insertLiveBlock("$$\n\n$$", len("$$\n"), true)
	snap := l.st.Buffer.Snapshot()
	caret := l.st.Selection().Head
	l.autoEditMath = liveAutoEditMath{
		active:  true,
		version: snap.Version(),
		start:   max(0, caret-len("$$\n")),
	}
}

var (
	liveMathHoverBg = s.LightDark(s.RGBA(0, 0, 0, 0.024), s.RGBA(255, 255, 255, 0.032))
	liveMathOpenBg  = s.LightDark(s.RGBA(0, 0, 0, 0.036), s.RGBA(255, 255, 255, 0.048))
)

func (l *liveReader) renderLiveMathBlock(block liveBlock, current editor.Block) {
	c := ui.Current()
	snap := l.st.Buffer.Snapshot()
	sourceRange := block.liveRange
	hasSource := sourceRange.end > sourceRange.start && sourceRange.end <= snap.Len()
	var source string
	if hasSource {
		source = snap.Slice(sourceRange.start, sourceRange.end)
	}
	tex := extractMathBlockTeX(source)
	autoOpen := hasSource && !l.st.ReadOnly &&
		l.autoEditMath.active &&
		l.autoEditMath.version == snap.Version() &&
		l.autoEditMath.start == sourceRange.start
	if autoOpen {
		l.autoEditMath = liveAutoEditMath{}
	}

	sourceOpen := ui.NewSignal(autoOpen)
	sourceText := ui.NewSignal(source)
	hovered := ui.NewSignal(false)

	l.watchLiveBlockSourceEdit(current, source, sourceOpen, sourceText, autoOpen)

	wrapper := ui.Column().
		Role(ui.RoleButton).
		Label(l10n.T("数学公式")).
		Focusable().
		FocusRing(false).
		OnHover(hovered.Set).
		Style(s.Dynamic(func() s.Attr {
			open := sourceOpen.Get()
			over := hovered.Get()
			liveTeX := tex
			if open {
				liveTeX = extractMathBlockTeX(sourceText.Get())
			}
			liveEmpty := strings.TrimSpace(liveTeX) == ""
			base := s.Of(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Radius(8),
				s.BorderWidth(1),
				s.BorderStyle(s.Solid),
				s.Cursor(s.CursorDefault),
			)
			if liveEmpty {
				border := appPalette.ButtonBorder
				bg := l.ctx.th.CodeBlockBackground
				if open || over {
					border = appPalette.ButtonBorderHover
					bg = appPalette.HoverBg
				}
				return s.Of(base, s.Padding(14, 16), s.Background(bg), s.BorderColor(border))
			}
			switch {
			case open:
				return s.Of(base, s.Padding(10, 8), s.Background(liveMathOpenBg), s.BorderColor(appPalette.BorderSubtle))
			case over:
				return s.Of(base, s.Padding(10, 8), s.Background(liveMathHoverBg), s.BorderColor(appPalette.BorderSubtle))
			default:
				return s.Of(base, s.Padding(10, 8), s.Background(s.Transparent), s.BorderColor(s.Transparent))
			}
		}))

	if hasSource && !l.st.ReadOnly {
		wrapper.OnClick(func() {
			l.clearBlockSelection()
			if sourceOpen.Peek() {
				sourceOpen.Set(false)
				return
			}
			sourceText.Set(source)
			sourceOpen.Set(true)
		})
	}

	wrapper.Children(func() {
		ui.Dynamic(func() {
			liveTeX := tex
			if sourceOpen.Get() {
				liveTeX = extractMathBlockTeX(sourceText.Get())
			}
			if strings.TrimSpace(liveTeX) == "" {
				emptyMathPlaceholderView(l.ctx.th)
				return
			}
			displayMathContent(l.ctx.math, l.ctx.th, liveTeX)
		})
	})

	if hasSource && !l.st.ReadOnly {
		l.attachLiveSourcePopover(c, wrapper, sourceOpen, sourceText, liveSourcePopoverSpec{
			title:          "LaTeX",
			fieldLabel:     l10n.T("公式源码"),
			place:          ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 8},
			matchAnchor:    true,
			autoFocusField: autoOpen,
			initialCaret:   len("$$\n"),
		})
	}
}

func (l *liveReader) renderLiveMermaidBlock(block liveBlock, diagram string, current editor.Block) {
	c := ui.Current()
	snap := l.st.Buffer.Snapshot()
	sourceRange := block.liveRange
	hasSource := sourceRange.end > sourceRange.start && sourceRange.end <= snap.Len()
	var source string
	if hasSource {
		source = snap.Slice(sourceRange.start, sourceRange.end)
	}

	sourceOpen := ui.NewSignal(false)
	sourceText := ui.NewSignal(source)
	hovered := ui.NewSignal(false)

	l.watchLiveBlockSourceEdit(current, source, sourceOpen, sourceText, false)

	wrapper := ui.Column().
		Role(ui.RoleButton).
		Label(l10n.T("Mermaid 图表")).
		Focusable().
		FocusRing(false).
		OnHover(hovered.Set).
		Style(s.Dynamic(func() s.Attr {
			border := appPalette.BorderSubtle
			if !l.st.ReadOnly && (sourceOpen.Get() || hovered.Get()) {
				border = appPalette.ButtonBorderHover
			}
			return s.Of(
				s.Width(s.Fill),
				s.Background(appPalette.EditorBg),
				s.BorderWidth(1),
				s.BorderStyle(s.Solid),
				s.BorderColor(border),
				s.Radius(l.ctx.th.CodeBlockRadius),
				s.Overflow(s.Clip),
				s.LetterSpacing(0),
				s.Cursor(s.CursorDefault),
			)
		}))

	if hasSource && !l.st.ReadOnly {
		wrapper.OnClick(func() {
			l.clearBlockSelection()
			if sourceOpen.Peek() {
				sourceOpen.Set(false)
				return
			}
			sourceText.Set(source)
			sourceOpen.Set(true)
		})
	}

	wrapper.Children(func() {
		ui.Dynamic(func() {
			mermaidDiagramContent(l.ctx.mermaid, l.ctx.th, diagram)
		})
	})

	if hasSource && !l.st.ReadOnly {
		l.attachLiveSourcePopover(c, wrapper, sourceOpen, sourceText, liveSourcePopoverSpec{
			title:       "Mermaid",
			fieldLabel:  l10n.T("Mermaid 源码"),
			place:       ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 8},
			matchAnchor: true,
		})
	}
}

func (l *liveReader) watchLiveBlockSourceEdit(current editor.Block, source string, sourceOpen *ui.Signal[bool], sourceText *ui.Signal[string], resumeBelow bool) {
	ui.Watch(sourceOpen.Get, func(open, wasOpen bool) {
		if !wasOpen || open || l.st.ReadOnly {
			return
		}
		snap := l.st.Buffer.Snapshot()
		if snap.Version() != l.version {
			return
		}
		lb, ok := l.liveBlockAtLine(snap, current.CurrentLine())
		if !ok || lb.end <= lb.start || lb.end > snap.Len() || snap.Slice(lb.start, lb.end) != source {
			return
		}
		sourceRange := lb.liveRange
		updated := sourceText.Peek()
		sel := l.st.Selection()
		resume := resumeBelow && sel.Anchor == sel.Head && sourceRange.start <= sel.Head && sel.Head <= sourceRange.end
		resumeBelow = false
		var edits []editor.Edit
		if updated != source {
			edits = append(edits, editor.Edit{Start: sourceRange.start, End: sourceRange.end, Text: updated})
		}
		if !resume {
			if len(edits) > 0 {
				l.st.ApplyEdits(
					edits,
					mapEditedOffset(sel.Anchor, sourceRange.start, sourceRange.end, len(updated)),
					mapEditedOffset(sel.Head, sourceRange.start, sourceRange.end, len(updated)),
				)
			}
			return
		}

		// 创建公式时正文光标曾在 $$ 内，关闭源码后将输入位置移到块下方
		nextLine := snap.LineOf(sourceRange.end) + 1
		at := snap.LineStart(nextLine)
		caret := at + len(updated) - len(source)
		if nextLine == snap.LineCount() {
			if at == sourceRange.end && len(edits) > 0 {
				edits[0].Text += "\n"
			} else {
				edits = append(edits, editor.Edit{Start: at, End: at, Text: "\n"})
			}
			caret++
		} else if strings.TrimSpace(snap.Line(nextLine)) != "" {
			edits = append(edits, editor.Edit{Start: at, End: at, Text: "\n"})
		}
		if len(edits) > 0 {
			l.st.ApplyEdits(edits, caret, caret)
		} else {
			l.st.Select(caret, caret)
		}
		if l.focusEditor != nil {
			l.focusEditor()
		}
	})
}

func (l *liveReader) attachLiveSourcePopover(c *ui.Context, anchor ui.Element, sourceOpen *ui.Signal[bool], sourceText *ui.Signal[string], spec liveSourcePopoverSpec) {
	ui.PopoverBase(anchor, sourceOpen, func(panel ui.Element) {
		focusField := spec.autoFocusField
		spec.autoFocusField = false
		editingFocused := ui.NewSignal(focusField)
		copied := ui.NewSignal(false)
		var cancelCopy func()
		ui.OnCleanup(func() {
			if cancelCopy != nil {
				cancelCopy()
			}
		})

		window := c.Size()
		panel.Focusable().FocusRing(false).Style(
			s.Direction(s.Vertical),
			s.Padding(0),
			s.Gap(0),
			s.Radius(12),
			s.Overflow(s.Clip),
			s.Background(appPalette.SurfaceElevated),
			s.BorderWidth(1),
			s.BorderStyle(s.Solid),
			s.BorderColor(func() s.Color {
				if editingFocused.Get() {
					return appPalette.FocusBorder
				}
				return appPalette.PopoverBorder
			}),
			popoverElevation(),
			s.Cursor(s.CursorDefault),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
				ExitDuration: 110 * time.Millisecond, ExitEase: ui.EaseOut,
			}),
			s.Enter(s.Translate(0, -4), s.Opacity(0)),
			s.Exit(s.Translate(0, -3), s.Opacity(0)),
			s.MaxWidth(func() float32 { return window.Get().Width - 24 }),
		)
		if !focusField {
			panel.Focus()
		}
		if spec.matchAnchor {
			panel.Style(s.Width(func() float32 {
				w := anchor.LayoutBounds().W
				if w <= 0 {
					return 540
				}
				return min(max(320, w), window.Get().Width-24)
			}))
		} else {
			panel.Style(s.Width(540))
		}

		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(32),
			s.Align(s.Center),
			s.Padding(0, 8, 0, 14),
			s.Background(appPalette.CodeBlockHeaderBg),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.BorderSubtle),
			s.Cursor(s.CursorDefault),
		).Children(func() {
			ui.Text(spec.title).Style(
				s.FontSize(11.5),
				s.FontWeight(s.Weight(500)),
				s.LetterSpacing(0.3),
				s.TextColor(appPalette.TextMuted),
			).Unselectable()
			ui.Spacer()
			ui.Box().
				Role(ui.RoleButton).
				Label(l10n.T("复制代码")).
				Tooltip(func() string {
					if copied.Get() {
						return l10n.T("已复制")
					}
					return l10n.T("复制")
				}).
				Focusable().
				FocusRing(false).
				Style(
					s.Width(24),
					s.Height(24),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorDefault),
					s.TextColor(appPalette.TextMuted),
					s.Hover(s.Background(appPalette.PillBg), s.TextColor(appPalette.TextPrimary)),
					s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.94)),
				).
				OnClick(func() {
					c.WriteClipboard(sourceText.Peek())
					copied.Set(true)
					if cancelCopy != nil {
						cancelCopy()
					}
					cancelCopy = c.After(1600*time.Millisecond, func() { copied.Set(false) })
				}).
				Children(func() {
					ui.Show(copied, func() {
						ui.Icon(icons.Check).Style(s.Width(13), s.Height(13), s.TextColor(appPalette.SuccessIcon))
					}, func() {
						ui.Icon(icons.Copy).Style(s.Width(13), s.Height(13))
					})
				})
		})

		ta := ui.TextAreaBase(sourceText).Lines(2, 16).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				sourceOpen.Set(false)
				return true
			})
		ta.Label(spec.fieldLabel).
			FocusRing(false).
			OnFocus(editingFocused.Set).
			Style(
				s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0),
				s.MaxHeight(func() float32 { return window.Get().Height * 0.55 }),
				s.Padding(12, 14),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.TextColor(appPalette.TextPrimary),
				s.CaretColor(appPalette.TextPrimary),
				s.FontSize(13),
				s.LineHeight(1.6),
				s.Font(l.ctx.th.CodeFont),
				s.Cursor(s.CursorText),
				liveImagePopoverContentMotion(),
			)
		if focusField {
			ta.SetTextSelection(spec.initialCaret, spec.initialCaret)
			ta.Focus()
		}
	}, spec.place)
}

func extractMermaidBlockSource(raw string) (string, bool) {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) == 0 {
		return "", false
	}
	for i, line := range lines {
		if _, content, quoted := nestedQuoteLineContent(line); quoted {
			lines[i] = content
		}
	}
	ch, fence, fenced := openingCodeFence(lines[0])
	if !fenced {
		return "", false
	}
	info := strings.Fields(strings.TrimLeft(strings.TrimSpace(lines[0]), string(ch)))
	if len(info) == 0 {
		return "", false
	}
	if _, syn := mdxmd.NormalizeCodeLanguage(info[0]); syn != "mermaid" {
		return "", false
	}
	body := lines[1:]
	if len(body) > 0 && codeFence(body[len(body)-1], ch, fence, true) {
		body = body[:len(body)-1]
	}
	return strings.Join(body, "\n"), true
}

func extractMathBlockTeX(raw string) string {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	for i, line := range lines {
		if _, content, quoted := quoteLineContent(line); quoted {
			lines[i] = content
		}
	}
	trimmed := strings.TrimSpace(strings.Join(lines, "\n"))
	if strings.HasPrefix(trimmed, "$$") {
		trimmed = strings.TrimPrefix(trimmed, "$$")
		trimmed = strings.TrimSuffix(trimmed, "$$")
	}
	return strings.TrimSpace(trimmed)
}
