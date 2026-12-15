package ui

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"mdx/internal/l10n"
	mdxmd "mdx/internal/markdown"
)

const (
	liveCodeRailGap         = 5
	liveCodeHeaderHeight    = 32
	liveCodeNavigationGroup = 7
)

type liveCode struct {
	lines, body liveLines
	language    string
	prefix      int
	closed      bool
}

func (l *liveReader) readCodeBlocks(snap editor.Snapshot) {
	l.codes = l.codes[:0]
	for _, block := range l.projection.blocks {
		if block.kind != parser.CodeBlock {
			continue
		}
		first, last := snap.LineOf(block.start), snap.LineOf(block.end)
		raw := snap.Slice(block.start, snap.LineEnd(first))
		ch, fence, fenced := openingCodeFence(raw)
		code := liveCode{lines: liveLines{first, last}, body: liveLines{first, last}}
		if fenced {
			info := strings.Fields(strings.TrimLeft(strings.TrimSpace(raw), string(ch)))
			if len(info) != 0 {
				code.language = info[0]
			}
			if _, syntax := mdxmd.NormalizeCodeLanguage(code.language); syntax == "mermaid" {
				continue
			}
			code.body.first++
			_, closeText, quoted := quoteLineContent(snap.Line(last))
			if !quoted {
				closeText = snap.Line(last)
			}
			code.closed = last > first && codeFence(closeText, ch, fence, true)
			if code.closed {
				code.body.last--
			} else {
				code.body.last = max(code.body.first, code.body.last)
			}
		}
		if code.body.first > code.body.last || code.body.last >= snap.LineCount() {
			continue
		}
		if p, _, ok := quoteLineContent(snap.Line(code.body.first)); ok {
			code.prefix = len(p)
		}
		l.codes = append(l.codes, code)
	}
}

func (l *liveReader) codeAtLine(line int) (liveCode, bool) {
	i := sort.Search(len(l.codes), func(i int) bool { return l.codes[i].lines.last >= line })
	if i < len(l.codes) && l.codes[i].lines.contains(line) {
		return l.codes[i], true
	}
	return liveCode{}, false
}

func (l *liveReader) layoutCodeBlock(snap editor.Snapshot, code liveCode, styles []editor.LineStyle, replacements []editor.Replacement, blocks []editor.Block) ([]editor.LineStyle, []editor.Replacement, []editor.Block) {
	th := l.ctx.th
	railWidth := th.QuoteBarWidth + liveCodeRailGap
	if code.body.first != code.lines.first {
		replacements = append(replacements, editor.Replacement{Start: snap.LineStart(code.lines.first), End: snap.LineStart(code.body.first)})
		styles = append(styles, editor.LineStyle{Line: code.lines.first, Navigation: editor.LineNavigation{Skip: true}})
	}
	if code.closed {
		line := code.lines.last
		replacements = append(replacements, editor.Replacement{Start: snap.LineStart(line), End: snap.LineStart(line + 1)})
		styles = append(styles, editor.LineStyle{Line: line, LineHeight: liveBlankLineHeight, Navigation: editor.LineNavigation{Skip: true}})
	}
	for line := code.body.first; line <= code.body.last; line++ {
		nav := editor.LineNavigation{Group: liveCodeNavigationGroup}
		inset := railWidth + th.FontSize*th.CodeBlockPadding
		if prefix, _, quoted := quoteLineContent(snap.Line(line)); quoted && code.prefix > 0 {
			nav.TextStart = len(prefix)
			inset += liveQuoteInset(th) * float32(quotePrefixDepth(prefix))
		}
		styles = append(styles, editor.LineStyle{
			Line: line, Font: editor.Font{Family: th.CodeFont, Size: th.FontSize * th.CodeSize},
			LineHeight: th.CodeLineHeight, Inset: inset,
			Background: th.CodeBlockBackground, BackgroundInset: inset - th.FontSize*th.CodeBlockPadding,
			Navigation: nav,
		})
	}
	header := editor.Block{
		Line: code.body.first, Above: true, Interactive: true, Height: liveCodeHeaderHeight,
		Content: func(el ui.Element, block editor.Block) {
			el.KeepFocus().Children(func() { l.liveCodeHeader(code, block) })
		},
	}
	return styles, replacements, append(blocks, header)
}

func (l *liveReader) liveCodeHeader(code liveCode, block editor.Block) {
	language := ui.NewSignal(code.language)
	currentCode := func() (liveCode, bool) {
		return l.codeAtLine(block.CurrentLine())
	}
	ui.Watch(l.st.Version, func(_, _ uint64) {
		if current, ok := currentCode(); ok {
			language.Set(current.language)
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(liveCodeHeaderHeight), s.Gap(liveCodeRailGap)).Children(func() {
		ui.Box().Role(ui.RoleButton).Label(l10n.T("拖动代码块")).KeepFocus().Style(
			s.Width(l.ctx.th.QuoteBarWidth), s.NoShrink(true), s.Background(l.ctx.th.QuoteBar),
			s.Radius(l.ctx.th.QuoteBarWidth/2), s.Cursor(s.CursorMove),
		).OnPointer(func(ev ui.PointerEvent) {
			if current, ok := currentCode(); ok {
				snap := l.st.Buffer.Snapshot()
				l.dragHandlePointer(current.lines, snap.LineStart(current.body.first)+current.prefix, ev)
			}
		})
		radius := l.ctx.th.CodeBlockRadius
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip), s.Radius(radius, radius, 0, 0)).Children(func() {
			codeBlockHeaderView(func() string {
				current, ok := currentCode()
				if !ok {
					return ""
				}
				snap := l.st.Buffer.Snapshot()
				return snap.Slice(snap.LineStart(current.body.first), snap.LineStart(current.body.last+1))
			}, language, func(next string) {
				current, ok := currentCode()
				if ok && !l.st.ReadOnly && current.lines.first < current.body.first && l.changeCodeLanguage(current.lines.first+1, next) {
					language.Set(next)
				}
			})
		})
	})
}

func (l *liveReader) codeRail(code liveCode) ui.Rect {
	top := l.lineY(code.body.first)
	bottom := l.lineBottom(code.body.last)
	return ui.Rect{X: l.st.TextX(), Y: top, W: l.ctx.th.QuoteBarWidth, H: bottom - top}
}

func (l *liveReader) drawCodeRails(p *ui.Painter, bounds ui.Rect) {
	first, last := l.st.VisibleLines()
	start := sort.Search(len(l.codes), func(i int) bool { return l.codes[i].body.last >= first })
	p.Clip(bounds, 0, func() {
		for _, code := range l.codes[start:] {
			if code.body.first > last {
				break
			}
			rail := l.codeRail(code)
			rail.X += bounds.X
			rail.Y += bounds.Y
			p.Fill(rail, l.ctx.th.QuoteBar, rail.W/2)
		}
	})
}

func (l *liveReader) codePointer(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputPointerDown || ev.Button != 0 || ev.Mods != 0 || l.st.ReadOnly {
		return false
	}
	code, ok := l.codeAtLine(l.lineAtY(ev.Y))
	if !ok || !l.codeRail(code).Contains(ui.Point{X: ev.X, Y: ev.Y}) {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	l.beginBlockDrag(code.lines, snap.LineStart(code.body.first)+code.prefix, ev.Y, true)
	return true
}

// codeInput keeps editing commands inside the code body at its first and last offsets.
func (l *liveReader) codeInput(ev editor.InputEvent) bool {
	if len(l.codes) == 0 || l.st.ReadOnly || ev.Kind != editor.InputKeyDown && ev.Kind != editor.InputCommand {
		return false
	}
	cmd := l.st.InputCommand(ev)
	switch cmd {
	case editor.Backspace, editor.Delete, editor.DeleteWordLeft, editor.DeleteWordRight,
		editor.DeleteSubwordLeft, editor.DeleteSubwordRight, editor.DeleteToLineStart, editor.DeleteToLineEnd:
	default:
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || len(l.st.Selections()) != 1 {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	code, ok := l.codeAtLine(line)
	if !ok || !code.body.contains(line) {
		return false
	}
	switch cmd {
	case editor.Backspace, editor.DeleteWordLeft, editor.DeleteSubwordLeft, editor.DeleteToLineStart:
		return code.lines.first < code.body.first && sel.Head <= snap.LineStart(code.body.first)+code.prefix
	case editor.Delete, editor.DeleteWordRight, editor.DeleteSubwordRight, editor.DeleteToLineEnd:
		if ev.Key == ui.KeyDelete && ev.Mods == 0 && l.deleteEmptyCodeBlock() {
			return true
		}
		return code.closed && sel.Head >= snap.LineEnd(code.body.last)
	}
	return false
}
