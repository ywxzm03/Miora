package ui

import (
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"

	mdxmd "mdx/internal/markdown"
)

type editorURLHover struct {
	active bool
	line   int
	start  int
	end    int
	url    string
}

func (h editorURLHover) matches(line int, u mdxmd.EditorURLSpan) bool {
	return h.active && h.line == line && h.start == u.Start && h.end == u.End
}

// markdownURLController 管理编辑模式的 URL 高亮与悬停/点击。
type markdownURLController struct {
	ed       *editor.State
	baseLang *editor.Language
	original *editor.Language
	openURL  func(string)

	el         ui.Element
	invalidate func()
	hl         *markdownEditorHighlighter

	hovered     editorURLHover
	lastPointer ui.Point
	pointerIn   bool
}

func isMarkdownEditor(ed *editor.State) bool {
	if ed == nil || ed.Buffer == nil {
		return false
	}
	lang := ed.Buffer.Language()
	return lang != nil && lang.Name == "Markdown"
}

func newMarkdownURLController(ed *editor.State, openURL func(string)) *markdownURLController {
	return &markdownURLController{
		ed:       ed,
		baseLang: syntax.LanguageNamed("markdown"),
		openURL:  openURL,
	}
}

func (c *markdownURLController) attach() {
	c.original = c.ed.Buffer.Language()
	c.ed.Buffer.SetLanguage(c.language())
}

func (c *markdownURLController) detach() {
	c.ed.Buffer.SetLanguage(c.original)
}

func (c *markdownURLController) language() *editor.Language {
	lang := *c.baseLang
	lang.Tokenizer = editor.HighlighterFunc(func(text editor.Snapshot, invalidate func()) editor.Highlighter {
		h := &markdownEditorHighlighter{
			ctrl:   c,
			base:   c.baseLang.Tokenizer,
			text:   text,
			states: []uint64{0},
			ready:  1,
		}
		if c.hl != nil && c.hl.text.Version() == text.Version() {
			// 新身份刷新 MyGo 的颜色缓存，行首状态仍可复用
			*h = *c.hl
		}
		c.invalidate = invalidate
		c.hl = h
		return h
	})
	return &lang
}

func (c *markdownURLController) handleInput(ev editor.InputEvent) bool {
	switch ev.Kind {
	case editor.InputPointerMove:
		c.lastPointer = ui.Point{X: ev.X, Y: ev.Y}
		c.pointerIn = true
		c.updateHover(c.lastPointer, ev.Mods)
		return false
	case editor.InputKeyDown:
		if c.pointerIn {
			c.updateHover(c.lastPointer, ev.Mods)
		}
		return false
	case editor.InputPointerDown:
		c.lastPointer = ui.Point{X: ev.X, Y: ev.Y}
		c.pointerIn = true
		c.updateHover(c.lastPointer, ev.Mods)
		if ev.Button == 0 && ev.Mods == ui.Cmd && ev.Clicks == 1 && c.hovered.active {
			if c.openURL != nil && ui.SafeToOpen(c.hovered.url) {
				c.openURL(c.hovered.url)
			}
			return true
		}
		return false
	default:
		return false
	}
}

func (c *markdownURLController) leave() {
	c.pointerIn = false
	c.setHovered(editorURLHover{})
}

func (c *markdownURLController) updateHover(p ui.Point, mods ui.Modifiers) {
	if !c.pointerIn || mods&ui.Cmd == 0 {
		c.setHovered(editorURLHover{})
		return
	}
	off, ok := c.ed.OffsetAt(p)
	if !ok {
		c.setHovered(editorURLHover{})
		return
	}
	snap := c.ed.Buffer.Snapshot()
	line := snap.LineOf(off)
	if !c.allowsLineURL(snap, line) {
		c.setHovered(editorURLHover{})
		return
	}
	col := off - snap.LineStart(line)
	for _, u := range mdxmd.FindMarkdownLineURLs(snap.Line(line)) {
		if col >= u.Start && col < u.End {
			c.setHovered(editorURLHover{
				active: true,
				line:   line,
				start:  u.Start,
				end:    u.End,
				url:    u.URL,
			})
			return
		}
	}
	c.setHovered(editorURLHover{})
}

func (c *markdownURLController) setHovered(next editorURLHover) {
	if c.hovered == next {
		return
	}
	c.hovered = next
	c.ed.Buffer.SetLanguage(c.language())
	if c.invalidate != nil {
		c.invalidate()
	}
	if c.el.Valid() {
		c.el.Relayout()
		c.el.Repaint()
	}
}

func (c *markdownURLController) allowsLineURL(snap editor.Snapshot, line int) bool {
	if c.hl == nil || c.hl.text.Version() != snap.Version() {
		return false
	}
	state, ready := c.hl.stateOf(line)
	return ready && !syntax.MarkdownFenced(state)
}

func (c *markdownURLController) drawUnderlines(p *ui.Painter, bounds ui.Rect) {
	if bounds.W <= 0 || bounds.H <= 0 || c.ed.Buffer == nil {
		return
	}
	snap := c.ed.Buffer.Snapshot()
	lineCount := snap.LineCount()
	if lineCount == 0 {
		return
	}

	scrollY := c.ed.ScrollY()
	viewH := c.ed.ViewportHeight()
	if viewH <= 0 {
		viewH = float64(bounds.H)
	}
	firstLine := sort.Search(lineCount, func(i int) bool {
		return c.ed.LineTop(i+1) > scrollY
	})
	if firstLine >= lineCount {
		return
	}

	p.Clip(bounds, 0, func() {
		for line := firstLine; line < lineCount; line++ {
			if c.ed.LineTop(line) >= scrollY+viewH {
				break
			}
			if !c.allowsLineURL(snap, line) {
				continue
			}
			text := snap.Line(line)
			urls := mdxmd.FindMarkdownLineURLs(text)
			if len(urls) == 0 {
				continue
			}
			lineStart := snap.LineStart(line)
			for _, u := range urls {
				color := editorURLColor
				if c.hovered.matches(line, u) {
					color = editorURLHoverColor
				}
				drawEditorRangeUnderline(p, c.ed, bounds, lineStart, text, u.Start, u.End, color)
			}
		}
	})
}

func drawEditorRangeUnderline(p *ui.Painter, ed *editor.State, bounds ui.Rect, lineStart int, lineText string, startCol, endCol int, color s.Color) {
	a, b := lineStart+startCol, lineStart+endCol
	ra, okA := ed.Rect(a)
	rb, okB := ed.Rect(b)
	if !okA || !okB {
		return
	}
	if ra.Y == rb.Y {
		if w := rb.X - ra.X; w > 0 {
			p.Fill(ui.Rect{X: bounds.X + ra.X, Y: bounds.Y + ra.Y + ra.H - 2, W: w, H: 1}, color, 0)
		}
		return
	}

	segStartX := ra.X
	curY := ra.Y
	curH := ra.H
	prevX := ra.X
	lastStep := ed.Font.Size * 0.6
	for col := startCol; col < endCol; {
		_, size := utf8.DecodeRuneInString(lineText[col:endCol])
		nextCol := col + max(size, 1)
		rn, ok := ed.Rect(lineStart + nextCol)
		if !ok {
			break
		}
		if rn.Y == curY {
			if step := rn.X - prevX; step > 0 {
				lastStep = step
			}
			prevX = rn.X
			col = nextCol
			continue
		}
		if endX := prevX + lastStep; endX > segStartX {
			p.Fill(ui.Rect{X: bounds.X + segStartX, Y: bounds.Y + curY + curH - 2, W: endX - segStartX, H: 1}, color, 0)
		}
		segStartX = rn.X
		prevX = rn.X
		curY = rn.Y
		curH = rn.H
		col = nextCol
	}
	if prevX > segStartX {
		p.Fill(ui.Rect{X: bounds.X + segStartX, Y: bounds.Y + curY + curH - 2, W: prevX - segStartX, H: 1}, color, 0)
	}
}

type markdownEditorHighlighter struct {
	ctrl           *markdownURLController
	base           editor.Tokenizer
	text           editor.Snapshot
	states         []uint64 // 已确认的行首状态和可能复用的后缀
	ready          int      // 已确认的前缀长度
	dirtyUntil     int      // 最后一个需要重新扫描的行
	scratch        []editor.Token
	bracketScratch []editor.Token
}

const markdownBracketWindow = 8 << 10

// EnclosingBrackets bounds Markdown bracket matching to the caret's nearby lines.
func (h *markdownEditorHighlighter) EnclosingBrackets(start, end int) (editor.Range, editor.Range, bool) {
	snap := h.text
	n := snap.Len()
	if n == 0 {
		return editor.Range{}, editor.Range{}, false
	}
	start = max(0, min(start, n))
	end = max(start, min(end, n))
	opens, closes := markdownBracketPairs(h.ctrl)
	if opens == "" || closes == "" {
		return editor.Range{}, editor.Range{}, false
	}
	brackets := opens + closes
	windowStart := max(0, start-markdownBracketWindow)
	windowEnd := min(n, end+markdownBracketWindow)
	if h.base == nil ||
		!markdownChunkContainsAny(snap, windowStart, min(start+1, n), opens) ||
		!markdownChunkContainsAny(snap, max(0, end-1), windowEnd, closes) {
		return editor.Range{}, editor.Range{}, false
	}

	caretLine := snap.LineOf(start)
	current := snap.Line(caretLine)
	from := max(snap.LineOf(windowStart), caretLine-1)
	to := min(snap.LineOf(windowEnd), caretLine+1)
	type openBracket struct {
		at   int
		pair int
	}
	var stack []openBracket
	var bestOpen, bestClose = -1, -1
	for line := from; line <= to; line++ {
		text := current
		if line != caretLine {
			text = snap.Line(line)
		}
		if !strings.ContainsAny(text, brackets) {
			continue
		}
		state, ready := h.stateOf(line)
		if !ready || syntax.MarkdownFenced(state) {
			continue
		}
		h.bracketScratch, _ = h.base.Tokenize(text, state, h.bracketScratch[:0])
		lineStart := snap.LineStart(line)
		for col := 0; col < len(text); col++ {
			c := text[col]
			open := strings.IndexByte(opens, c)
			close := strings.IndexByte(closes, c)
			if open < 0 && close < 0 {
				continue
			}
			if !markdownBracketToken(h.bracketScratch, col) {
				continue
			}
			at := lineStart + col
			if at < windowStart || at >= windowEnd {
				continue
			}
			if open >= 0 {
				stack = append(stack, openBracket{at: at, pair: open})
				continue
			}
			if len(stack) == 0 || closes[stack[len(stack)-1].pair] != c {
				continue
			}
			openAt := stack[len(stack)-1].at
			stack = stack[:len(stack)-1]
			if openAt <= start && at+1 >= end && openAt > bestOpen {
				bestOpen, bestClose = openAt, at+1
			}
		}
	}
	if bestOpen < 0 {
		return editor.Range{}, editor.Range{}, false
	}
	return editor.Range{Start: bestOpen, End: bestOpen + 1}, editor.Range{Start: bestClose - 1, End: bestClose}, true
}

func markdownChunkContainsAny(snap editor.Snapshot, from, to int, chars string) bool {
	found := false
	snap.Chunks(from, to, func(text string) bool {
		found = strings.ContainsAny(text, chars)
		return !found
	})
	return found
}

func markdownBracketPairs(ctrl *markdownURLController) (string, string) {
	if ctrl == nil || ctrl.baseLang == nil {
		return "([{", ")]}"
	}
	var opens, closes string
	for _, pair := range ctrl.baseLang.Brackets {
		if len(pair.Open) == 1 && len(pair.Close) == 1 && pair.Open != "<" {
			opens += pair.Open
			closes += pair.Close
		}
	}
	return opens, closes
}

func markdownBracketToken(tokens []editor.Token, col int) bool {
	start := 0
	for _, token := range tokens {
		if col < token.End {
			switch token.Kind {
			case editor.TokenString, editor.TokenComment, editor.TokenRegexp, editor.TokenEscape, editor.TokenCode:
				return false
			default:
				return col >= start
			}
		}
		start = token.End
	}
	return true
}

func (h *markdownEditorHighlighter) Edit(old, next editor.Snapshot, changes []editor.Change) {
	h.text = next
	if len(changes) == 0 {
		return
	}
	h.ctrl.hovered = editorURLHover{}
	if h.ready == len(h.states) {
		h.dirtyUntil = -1
	} else {
		// 部分状态已重新计算，收敛位置必须越过新旧状态的接缝
		h.dirtyUntil = max(h.dirtyUntil, h.ready-1)
	}
	for _, change := range changes {
		newLine := next.LineOf(change.NewStart)
		newEnd := next.LineOf(change.NewEnd)
		removed := old.LineOf(change.OldEnd) - old.LineOf(change.OldStart)
		added := newEnd - newLine
		from := newLine + 1
		oldEnd := newLine + removed
		// 调整旧后缀的行号。改动跨出缓存时，只有改动行之前的状态可保留
		if from < len(h.states) {
			switch {
			case oldEnd >= len(h.states)-1:
				h.states = h.states[:from]
			case removed != added:
				h.states = slices.Replace(h.states, from, oldEnd+1, make([]uint64, added)...)
			}
		}
		h.ready = min(h.ready, from)
		if h.dirtyUntil > oldEnd {
			h.dirtyUntil += added - removed
		} else {
			h.dirtyUntil = newEnd
		}
	}
}

func (h *markdownEditorHighlighter) Highlight(last int, budget time.Duration) bool {
	last = min(last, h.text.LineCount()-1)
	start := time.Now()
	count, bytes := 0, 0
	for h.ready <= last {
		line := h.text.Line(h.ready - 1)
		next := h.states[h.ready-1]
		// 围栏和 HTML 注释才会让初始状态延续到下一行
		if next != 0 || strings.ContainsAny(line, "`~<") {
			h.scratch, next = h.base.Tokenize(line, next, h.scratch[:0])
		}
		if h.ready < len(h.states) {
			if h.ready > h.dirtyUntil && h.states[h.ready] == next {
				h.ready = len(h.states)
				continue
			}
			h.states[h.ready] = next
		} else {
			h.states = append(h.states, next)
		}
		h.ready++
		count++
		bytes += len(line)
		if h.ready <= last && (count == 64 || bytes >= 16<<10) {
			if time.Since(start) >= budget {
				return false
			}
			count, bytes = 0, 0
		}
	}
	return true
}

func (h *markdownEditorHighlighter) stateOf(line int) (uint64, bool) {
	if line < 0 || line >= h.ready {
		return 0, false
	}
	return h.states[line], true
}

func (h *markdownEditorHighlighter) Tokens(line int, text string, dst []editor.Token) ([]editor.Token, bool) {
	state, ready := h.stateOf(line)
	if !ready {
		return dst, false
	}
	if syntax.MarkdownFenced(state) {
		h.scratch, _ = h.base.Tokenize(text, state, h.scratch[:0])
		return append(dst, h.scratch...), true
	}
	urls := mdxmd.FindMarkdownLineURLs(text)
	if state == 0 && !markdownNeedsTokens(text) {
		if len(urls) == 0 {
			return dst, true
		}
		base := []editor.Token{{End: len(text), Kind: editor.TokenText}}
		return overlayEditorURLTokens(dst, base, len(text), urls, line, h.ctrl.hovered), true
	}
	h.scratch, _ = h.base.Tokenize(text, state, h.scratch[:0])
	if len(urls) == 0 {
		return append(dst, h.scratch...), true
	}
	return overlayEditorURLTokens(dst, h.scratch, len(text), urls, line, h.ctrl.hovered), true
}

func markdownNeedsTokens(text string) bool {
	if strings.ContainsAny(text, "#*_~`[]()!<>\\|^>") {
		return true
	}
	trimmed := strings.TrimLeft(text, " \t")
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "+ ") ||
		strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "=") {
		return true
	}
	digits := 0
	for digits < len(trimmed) && digits < 9 && trimmed[digits] >= '0' && trimmed[digits] <= '9' {
		digits++
	}
	return digits > 0 && digits+1 < len(trimmed) &&
		(trimmed[digits] == '.' || trimmed[digits] == ')') &&
		(trimmed[digits+1] == ' ' || trimmed[digits+1] == '\t')
}

func overlayEditorURLTokens(dst, base []editor.Token, lineLen int, urls []mdxmd.EditorURLSpan, line int, hovered editorURLHover) []editor.Token {
	// 补齐整行，保证字节区间连续
	if len(base) == 0 || base[len(base)-1].End < lineLen {
		base = append(base, editor.Token{End: lineLen, Kind: editor.TokenText})
	}

	uIdx := 0
	pos := 0
	for _, tok := range base {
		tokEnd := min(tok.End, lineLen)
		for pos < tokEnd {
			for uIdx < len(urls) && urls[uIdx].End <= pos {
				uIdx++
			}
			if uIdx >= len(urls) || urls[uIdx].Start >= tokEnd {
				dst = appendEditorURLToken(dst, tokEnd, tok.Kind)
				pos = tokEnd
				break
			}
			u := urls[uIdx]
			if pos < u.Start {
				dst = appendEditorURLToken(dst, u.Start, tok.Kind)
			}
			segEnd := min(u.End, tokEnd)
			kind := editor.TokenVariable
			if hovered.matches(line, u) {
				kind = editor.TokenInvalid
			}
			dst = appendEditorURLToken(dst, segEnd, kind)
			pos = segEnd
		}
	}
	return dst
}

func appendEditorURLToken(dst []editor.Token, end int, kind editor.TokenKind) []editor.Token {
	if end <= 0 {
		return dst
	}
	if n := len(dst); n > 0 {
		if end <= dst[n-1].End {
			return dst
		}
		if dst[n-1].Kind == kind {
			dst[n-1].End = end
			return dst
		}
	}
	return append(dst, editor.Token{End: end, Kind: kind})
}
