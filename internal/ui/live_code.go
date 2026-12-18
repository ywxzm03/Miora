package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

const (
	liveCodeHeaderHeight       = 32
	liveCodeBodyPadTop         = 8
	liveCodeBodyPadBottom      = 10
	liveCodeHeaderBlockHeight  = liveCodeHeaderHeight + liveCodeBodyPadTop
	liveCodeNavigationGroup    = 7
	emptyCodeDeleteDoubleDelay = 500 * time.Millisecond
)

type liveEmptyCodeDelete struct {
	key     ui.Key
	line    int
	version uint64
	at      time.Time
}

type liveCode struct {
	lines, body liveLines
	language    string
	prefix      int
	quoteDepth  int
	stripIndent int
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
		if _, content, quoted := nestedQuoteLineContent(raw); quoted {
			raw = content
		}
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
			_, closeText, quoted := nestedQuoteLineContent(snap.Line(last))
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
		if p, depth, _, ok := quoteLinePrefixLimit(snap.Line(code.body.first), 0); ok {
			code.prefix = len(p)
			code.quoteDepth = depth
		}
		if fenced {
			openLine := snap.Line(first)
			if _, content, quoted := nestedQuoteLineContent(openLine); quoted {
				openLine = content
			}
			fenceIndent := 0
			for fenceIndent < len(openLine) && (openLine[fenceIndent] == ' ' || openLine[fenceIndent] == '\t') {
				fenceIndent++
			}
			code.stripIndent = fenceIndent
		} else {
			minIndent := -1
			for line := code.body.first; line <= code.body.last; line++ {
				text := snap.Line(line)
				if _, content, quoted := nestedQuoteLineContent(text); quoted {
					text = content
				}
				if strings.TrimSpace(text) == "" {
					continue
				}
				indent := 0
				for indent < len(text) && (text[indent] == ' ' || text[indent] == '\t') {
					indent++
				}
				if minIndent < 0 || indent < minIndent {
					minIndent = indent
				}
			}
			if minIndent > 0 {
				code.stripIndent = minIndent
			}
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

func (code liveCode) bodyPrefix(text string) (prefix, indent int) {
	if quote, _, _, quoted := quoteLinePrefixLimit(text, code.quoteDepth); quoted && code.prefix > 0 {
		prefix = len(quote)
	}
	body := text[prefix:]
	indent = min(code.stripIndent, len(body)-len(strings.TrimLeft(body, " \t")))
	return prefix, indent
}

func (l *liveReader) layoutCodeBlock(snap editor.Snapshot, code liveCode, styles []editor.LineStyle, replacements []editor.Replacement, blocks []editor.Block) ([]editor.LineStyle, []editor.Replacement, []editor.Block) {
	th := l.ctx.th
	quoteOffset := liveQuoteInset(th) * float32(code.quoteDepth)
	setStyle := func(st editor.LineStyle) {
		for i := range styles {
			if styles[i].Line == st.Line {
				styles[i] = st
				return
			}
		}
		styles = append(styles, st)
	}
	if code.body.first != code.lines.first {
		replacements = append(replacements, editor.Replacement{Start: snap.LineStart(code.lines.first), End: snap.LineStart(code.body.first)})
		setStyle(editor.LineStyle{Line: code.lines.first, Navigation: editor.LineNavigation{Skip: true}})
	}
	if code.closed {
		line := code.lines.last
		replacements = append(replacements, editor.Replacement{Start: snap.LineStart(line), End: snap.LineStart(line + 1)})
		setStyle(editor.LineStyle{Line: line, LineHeight: liveBlankLineHeight, Navigation: editor.LineNavigation{Skip: true}})
	}
	for line := code.body.first; line <= code.body.last; line++ {
		nav := editor.LineNavigation{Group: liveCodeNavigationGroup}
		inset := quoteOffset + th.FontSize*th.CodeBlockPadding
		prefix, indent := code.bodyPrefix(snap.Line(line))
		nav.TextStart = prefix + indent
		if indent > 0 {
			from := snap.LineStart(line) + prefix
			replacements = append(replacements, editor.Replacement{Start: from, End: from + indent})
		}
		setStyle(editor.LineStyle{
			Line: line, Font: editor.Font{Family: th.CodeFont, Size: th.FontSize * th.CodeSize},
			LineHeight: th.CodeLineHeight, Inset: inset,
			Background: th.CodeBlockBackground, BackgroundInset: inset - th.FontSize*th.CodeBlockPadding,
			Navigation: nav,
		})
	}
	header := editor.Block{
		Line: code.body.first, Above: true, Interactive: true, Height: liveCodeHeaderBlockHeight,
		ContentKey: fmt.Sprintf("code-hdr:%.1f:%t:%s", quoteOffset, l.st.ReadOnly, th.CodeFont),
		Content: func(el ui.Element, block editor.Block) {
			el.Focusable().FocusRing(false)
			if quoteOffset > 0 {
				el.Style(s.PaddingLeft(quoteOffset))
			}
			el.Children(func() { l.liveCodeHeader(code, block) })
		},
	}
	radius := th.CodeBlockRadius
	footer := editor.Block{
		Line: code.body.last, Interactive: true, Height: liveCodeBodyPadBottom,
		ContentKey: fmt.Sprintf("code-ftr:%.1f:%.1f", quoteOffset, radius),
		Content: func(el ui.Element, _ editor.Block) {
			el.Focusable().FocusRing(false)
			if quoteOffset > 0 {
				el.Style(s.PaddingLeft(quoteOffset))
			}
			el.Children(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Height(liveCodeBodyPadBottom),
					s.Background(th.CodeBlockBackground),
					s.Radius(0, 0, radius, radius),
				)
			})
		},
	}
	return styles, replacements, append(blocks, header, footer)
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
	radius := l.ctx.th.CodeBlockRadius
	ui.Column().Style(s.Width(s.Fill), s.Height(liveCodeHeaderBlockHeight), s.MinWidth(0), s.Overflow(s.Clip), s.Radius(radius, radius, 0, 0)).Children(func() {
		codeBlockHeaderView(func() string {
			current, ok := currentCode()
			if !ok {
				return ""
			}
			snap := l.st.Buffer.Snapshot()
			return snap.Slice(snap.LineStart(current.body.first), snap.LineStart(current.body.last+1))
		}, language, func(next string) {
			current, ok := currentCode()
			if ok && !l.st.ReadOnly && current.lines.first < current.body.first && l.ctx.onChangeLang(current.lines.first+1, next) {
				language.Set(next)
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(liveCodeBodyPadTop), s.Background(l.ctx.th.CodeBlockBackground))
	})
}

func (l *liveReader) drawCodeFrames(p *ui.Painter, bounds ui.Rect) {
	if len(l.codes) == 0 {
		return
	}
	first, last := l.st.VisibleLines()
	start := sort.Search(len(l.codes), func(i int) bool { return l.codes[i].body.last >= first })
	border := l.ctx.th.CodeBlockBorder
	radius := l.ctx.th.CodeBlockRadius
	textW := l.st.TextWidth()
	if textW <= 0 {
		return
	}
	snap := l.st.Buffer.Snapshot()
	selected, hasSelection := l.activeBlockSelection(snap)
	p.Clip(bounds, 0, func() {
		for _, code := range l.codes[start:] {
			if code.body.first > last {
				break
			}
			quoteOffset := liveQuoteInset(l.ctx.th) * float32(code.quoteDepth)
			w := textW - quoteOffset
			if w <= 0 {
				continue
			}
			top := l.lineY(code.body.first)
			bottom := l.lineBottom(code.body.last)
			if bottom <= top {
				continue
			}
			box := ui.Rect{
				X: bounds.X + l.st.TextX() + quoteOffset,
				Y: bounds.Y + top,
				W: w,
				H: bottom - top,
			}
			if hasSelection && selected.kind == liveSelectCode && selected.firstLine == code.lines.first {
				p.Border(box, l.ctx.th.Link, 2, radius)
			} else {
				p.Border(box, border, 1, radius)
			}
			l.drawBlockInsertEdge(p, box, snap.LineStart(code.lines.first))
		}
	})
}

func (l *liveReader) isEmptyFencedCode(snap editor.Snapshot, code liveCode) bool {
	if code.lines.first >= code.body.first || !code.closed {
		return false
	}
	for line := code.body.first; line <= code.body.last; line++ {
		text := snap.Line(line)
		if _, content, quoted := nestedQuoteLineContent(text); quoted {
			text = content
		}
		if strings.TrimSpace(text) != "" {
			return false
		}
	}
	return true
}

// codeInput keeps editing commands inside the code body at its first and last offsets,
// exits the code block on Enter, and inserts a newline inside on Shift+Enter.
func (l *liveReader) codeInput(ev editor.InputEvent, previousDelete liveEmptyCodeDelete) bool {
	if len(l.codes) == 0 || l.st.ReadOnly || ev.Kind != editor.InputKeyDown && ev.Kind != editor.InputCommand {
		return false
	}
	if ev.Kind == editor.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyLeft || ev.Key == ui.KeyRight) {
		return l.navigateCodeEdge(ev.Key)
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && (ev.Mods == 0 || ev.Mods == ui.Shift) {
		if len(l.st.Selections()) != 1 {
			return false
		}
		sel := l.st.Selection()
		snap := l.st.Buffer.Snapshot()
		line := snap.LineOf(sel.Head)
		code, ok := l.codeAtLine(line)
		if !ok || !code.body.contains(line) {
			return false
		}
		if ev.Mods == 0 {
			return l.exitCodeBlockBelow(snap, code)
		}
		first, last := snap.LineOf(min(sel.Anchor, sel.Head)), snap.LineOf(max(sel.Anchor, sel.Head))
		if !code.body.contains(first) || !code.body.contains(last) {
			return true
		}
		if prefix, body, quoted := nestedQuoteLineContent(snap.Line(first)); quoted {
			indent := body[:len(body)-len(strings.TrimLeft(body, " \t"))]
			l.st.Insert("\n" + prefix + indent)
			return true
		}
		return l.st.Run(editor.Newline)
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
	if ev.Kind == editor.InputKeyDown && ev.Mods == 0 && !ev.Repeat &&
		(ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && l.isEmptyFencedCode(snap, code) {
		now := ev.Time
		if now.IsZero() {
			now = time.Now()
		}
		if previousDelete.key == ev.Key && previousDelete.line == code.lines.first &&
			previousDelete.version == snap.Version() && now.Sub(previousDelete.at) <= emptyCodeDeleteDoubleDelay {
			return l.deleteEmptyCodeBlock()
		}
		l.emptyCodeDelete = liveEmptyCodeDelete{key: ev.Key, line: code.lines.first, version: snap.Version(), at: now}
		return true
	}
	switch cmd {
	case editor.Backspace, editor.DeleteWordLeft, editor.DeleteSubwordLeft, editor.DeleteToLineStart:
		return code.lines.first < code.body.first && sel.Head <= snap.LineStart(code.body.first)+code.prefix+code.stripIndent
	case editor.Delete, editor.DeleteWordRight, editor.DeleteSubwordRight, editor.DeleteToLineEnd:
		return code.closed && sel.Head >= snap.LineEnd(code.body.last)
	}
	return false
}

// navigateCodeEdge makes room at the document edges without entering the hidden fences.
func (l *liveReader) navigateCodeEdge(key ui.Key) bool {
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || len(l.st.Selections()) != 1 {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	code, ok := l.codeAtLine(line)
	if !ok {
		return false
	}
	block := liveRange{snap.LineStart(code.lines.first), snap.LineEnd(code.lines.last)}
	if key == ui.KeyLeft && line == code.body.first {
		prefix, indent := code.bodyPrefix(snap.Line(line))
		if sel.Head != snap.LineStart(line)+prefix+indent {
			return false
		}
		if code.lines.first == 0 {
			return l.enterBlockInsert(snap, true, block.start, sel.Head, block)
		}
		if previous := code.lines.first - 1; strings.TrimSpace(snap.Line(previous)) == "" {
			at := snap.LineEnd(previous)
			l.st.Select(at, at)
			return true
		}
	}
	if key == ui.KeyRight && line == code.body.last && sel.Head == snap.LineEnd(line) {
		// 未闭合的围栏会把文末新增的段落继续解析为代码
		if code.lines.first != code.body.first && !code.closed {
			return false
		}
		if liveBlockAtBottom(snap, block.start, block.end) {
			return l.enterBlockInsert(snap, false, block.end, sel.Head, block)
		}
		if code.closed {
			at := snap.LineStart(code.lines.last + 1)
			l.st.Select(at, at)
			return true
		}
	}
	return false
}

func (l *liveReader) exitCodeBlockBelow(snap editor.Snapshot, code liveCode) bool {
	afterLine := code.lines.last + 1
	switch {
	case afterLine >= snap.LineCount():
		end := snap.LineEnd(code.lines.last)
		l.st.ReplaceRange(end, end, "\n", end+1)
	case strings.TrimSpace(snap.Line(afterLine)) == "":
		at := snap.LineStart(afterLine)
		l.st.Select(at, at)
	default:
		at := snap.LineStart(afterLine)
		l.st.ReplaceRange(at, at, "\n", at)
	}
	return true
}
