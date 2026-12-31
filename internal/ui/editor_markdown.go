package ui

import (
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/syntax"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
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

	refreshView func()
	invalidate  func()
	hl          *markdownEditorHighlighter

	hovered     editorURLHover
	lastPointer ui.Point
	pointerIn   bool
	urlScratch  []mdxmd.EditorURLSpan

	linkVersion uint64
	linkLine    int
	linkReady   bool
	linkSpans   []markdownLinkSpan
}

type markdownLinkSpan struct {
	start, end int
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
	c.hl, c.invalidate, c.refreshView = nil, nil, nil
}

func (c *markdownURLController) language() *editor.Language {
	lang := *c.baseLang
	lang.Tokenizer = editor.HighlighterFunc(func(text editor.Snapshot, invalidate func()) editor.Highlighter {
		h := &markdownEditorHighlighter{
			ctrl:   c,
			base:   c.baseLang.Tokenizer,
			text:   text,
			states: []markdownHighlightState{{}},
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
	if c.refreshView != nil {
		c.refreshView()
	}
}

// linkRange returns the visible label range of the Markdown link at offset.
func (c *markdownURLController) linkRange(off int) (int, int, bool) {
	if c.ed == nil || c.ed.Buffer == nil {
		return 0, 0, false
	}
	snap := c.ed.Buffer.Snapshot()
	line := snap.LineOf(off)
	lineText := snap.Line(line)
	col := off - snap.LineStart(line)
	for _, u := range mdxmd.FindMarkdownLineURLs(lineText) {
		if col >= u.Start && col < u.End {
			return 0, 0, false
		}
	}
	windowed := snap.LineCount() > liveWindowThreshold
	if !c.linkReady || c.linkVersion != snap.Version() || (windowed && c.linkLine != line) {
		c.linkReady = true
		c.linkVersion = snap.Version()
		c.linkLine = line
		c.linkSpans = c.linkSpans[:0]
		if windowed {
			// 大文档仅解析当前所在局部段落，避免点击链接触发全篇 AST 构建
			firstLine, lastLine := line, line
			for firstLine > 0 && line-firstLine < 32 && strings.TrimSpace(snap.Line(firstLine-1)) != "" {
				firstLine--
			}
			lineCount := snap.LineCount()
			for lastLine+1 < lineCount && lastLine-line < 32 && strings.TrimSpace(snap.Line(lastLine+1)) != "" {
				lastLine++
			}
			baseOff := snap.LineStart(firstLine)
			seg := snap.Slice(baseOff, snap.LineEnd(lastLine))
			if strings.IndexByte(seg, '[') >= 0 {
				doc := parser.New(mdxmd.PreviewExtensions)
				doc.Set(seg)
				for i := 1; i < doc.Len(); i++ {
					c.collectLinkSpans(doc.Inlines(i), baseOff)
				}
			}
		} else {
			doc := parser.New(mdxmd.PreviewExtensions)
			doc.Set(snap.String())
			for i := 1; i < doc.Len(); i++ {
				c.collectLinkSpans(doc.Inlines(i), 0)
			}
		}
	}
	for _, span := range c.linkSpans {
		if span.start <= off && off <= span.end {
			return span.start, span.end, true
		}
	}
	return 0, 0, false
}

func (c *markdownURLController) collectLinkSpans(in []parser.Inline, baseOff int) {
	for i := 0; i < len(in); i++ {
		n := in[i]
		if n.Kind != parser.Link || n.Dest == "" || n.Pending || n.Auto {
			continue
		}
		start, end := -1, -1
		for k := i + 1; k < n.Next; {
			child := in[k]
			if child.Kind == parser.Image {
				k = max(child.Next, k+1)
				continue
			}
			if child.Kind != parser.SoftBreak && child.Kind != parser.LineBreak && child.Start < child.End {
				if start < 0 || child.Start < start {
					start = child.Start
				}
				if child.End > end {
					end = child.End
				}
			}
			k++
		}
		if start >= 0 && start < end {
			c.linkSpans = append(c.linkSpans, markdownLinkSpan{start: baseOff + start, end: baseOff + end})
		}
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
			if snap.LineEnd(line) <= snap.LineStart(line) {
				continue
			}
			text := snap.Line(line)
			c.urlScratch = mdxmd.AppendMarkdownLineURLs(text, c.urlScratch[:0])
			if len(c.urlScratch) == 0 {
				continue
			}
			lineStart := snap.LineStart(line)
			for _, u := range c.urlScratch {
				color := editorURLColor
				if c.hovered.matches(line, u) {
					color = editorURLHoverColor
				}
				drawEditorRangeRule(p, c.ed, bounds, lineStart, text, u.Start, u.End, color, 1, -2)
			}
		}
	})
}

func drawEditorRangeRule(p *ui.Painter, ed *editor.State, bounds ui.Rect, lineStart int, lineText string, startCol, endCol int, color s.Color, vertical, offset float32) {
	a, b := lineStart+startCol, lineStart+endCol
	ra, okA := ed.Rect(a)
	rb, okB := ed.Rect(b)
	if !okA || !okB {
		return
	}
	if ra.Y == rb.Y {
		if w := rb.X - ra.X; w > 0 {
			p.Fill(ui.Rect{X: bounds.X + ra.X, Y: bounds.Y + ra.Y + ra.H*vertical + offset, W: w, H: 1}, color, 0)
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
			p.Fill(ui.Rect{X: bounds.X + segStartX, Y: bounds.Y + curY + curH*vertical + offset, W: endX - segStartX, H: 1}, color, 0)
		}
		segStartX = rn.X
		prevX = rn.X
		curY = rn.Y
		curH = rn.H
		col = nextCol
	}
	if prevX > segStartX {
		p.Fill(ui.Rect{X: bounds.X + segStartX, Y: bounds.Y + curY + curH*vertical + offset, W: prevX - segStartX, H: 1}, color, 0)
	}
}

type markdownEditorHighlighter struct {
	ctrl        *markdownURLController
	base        editor.Tokenizer
	text        editor.Snapshot
	states      []markdownHighlightState // 已确认的行首状态和可能复用的后缀（无指针结构）
	langs       []*syntax.Language       // 围栏代码语言查表，避免在 states 中存指针
	ready       int                      // 已确认的前缀长度
	dirtyUntil  int                      // 最后一个需要重新扫描的行
	scratch      []editor.Token
	baseScratch  []editor.Token
	styles       []markdownInlineStyle
	urlScratch   []mdxmd.EditorURLSpan
	delimScratch []markdownInlineDelimiter
}

type markdownHighlightState struct {
	base uint64
	code uint64
	lang uint16 // 0 表示无外置语言，>0 对应 langs[lang-1]
}

func (h *markdownEditorHighlighter) internLang(lang *syntax.Language) uint16 {
	if lang == nil {
		return 0
	}
	for i, existing := range h.langs {
		if existing == lang {
			return uint16(i + 1)
		}
	}
	h.langs = append(h.langs, lang)
	return uint16(len(h.langs))
}

// EnclosingBrackets disables bracket-match outlines in Markdown prose.
func (h *markdownEditorHighlighter) EnclosingBrackets(int, int) (editor.Range, editor.Range, bool) {
	return editor.Range{}, editor.Range{}, false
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
				oldLen := len(h.states)
				newLen := oldLen - (oldEnd + 1 - from) + added
				if newLen > cap(h.states) {
					h.states = slices.Grow(h.states, newLen-oldLen)
				}
				h.states = h.states[:newLen]
				copy(h.states[from+added:], h.states[oldEnd+1:oldLen])
				clear(h.states[from : from+added])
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
	if h.ready > last {
		return true
	}
	if need := last + 1 - len(h.states); need > 0 {
		h.states = slices.Grow(h.states, need)
	}
	start := time.Now()
	count, bytes := 0, 0
	var pending []byte

	for h.ready <= last {
		startLine := h.ready - 1
		endLine := last - 1
		startOff := h.text.LineStart(startLine)
		endOff := h.text.LineEnd(endLine)
		pending = pending[:0]
		timedOut := false
		jumped := false

		// 逐行流式推进状态机，常规文本行直接引用块切片避免逐行拷贝字符串
		advanceLine := func(line string) bool {
			next := h.states[h.ready-1]
			// 围栏和 HTML 注释才会让初始状态延续到下一行
			if next.base != 0 || strings.ContainsAny(line, "`~<") {
				h.scratch, next = h.tokenize(line, next, h.scratch[:0])
			}
			if h.ready < len(h.states) {
				if h.ready > h.dirtyUntil && h.states[h.ready] == next {
					h.ready = len(h.states)
					jumped = true
					return false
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
					timedOut = true
					return false
				}
				count, bytes = 0, 0
			}
			return h.ready <= last
		}

		h.text.Chunks(startOff, endOff, func(chunk string) bool {
			for len(chunk) > 0 {
				nl := strings.IndexByte(chunk, '\n')
				if nl < 0 {
					pending = append(pending, chunk...)
					return true
				}
				var line string
				if len(pending) > 0 {
					pending = append(pending, chunk[:nl]...)
					line = unsafe.String(unsafe.SliceData(pending), len(pending))
					pending = pending[:0]
				} else {
					line = chunk[:nl]
				}
				chunk = chunk[nl+1:]
				if !advanceLine(line) {
					return false
				}
			}
			return true
		})
		if timedOut {
			return false
		}
		if !jumped && h.ready <= endLine+1 {
			line := ""
			if len(pending) > 0 {
				line = unsafe.String(unsafe.SliceData(pending), len(pending))
			}
			if !advanceLine(line) && timedOut {
				return false
			}
		}
	}
	return true
}

func (h *markdownEditorHighlighter) stateOf(line int) (uint64, bool) {
	if line < 0 || line >= h.ready {
		return 0, false
	}
	return h.states[line].base, true
}

func (h *markdownEditorHighlighter) tokenize(text string, state markdownHighlightState, dst []editor.Token) ([]editor.Token, markdownHighlightState) {
	if state.lang != 0 {
		lang := h.langs[state.lang-1]
		// 围栏边界仍由 Markdown lexer 判断，块内沿用语言自己的跨行状态
		if _, _, fence := openingCodeFence(text); fence {
			if tokens, next := h.base.Tokenize(text, state.base, dst); !syntax.MarkdownFenced(next) {
				return tokens, markdownHighlightState{base: next}
			}
		}
		dst, state.code = lang.Tokenizer.Tokenize(text, state.code, dst)
		return dst, state
	}
	var next markdownHighlightState
	dst, next.base = h.base.Tokenize(text, state.base, dst)
	if !syntax.MarkdownFenced(state.base) && syntax.MarkdownFenced(next.base) {
		_, fenceLen, _ := openingCodeFence(text)
		info := strings.TrimSpace(strings.TrimSpace(text)[fenceLen:])
		if end := strings.IndexAny(info, " \t"); end >= 0 {
			info = info[:end]
		}
		if lang := mdxmd.ResolveCodeLanguage(info); lang != nil && lang.Tokenizer != nil && lang != syntax.LanguageNamed(info) {
			next.lang = h.internLang(lang)
		}
	}
	return dst, next
}

func (h *markdownEditorHighlighter) Tokens(line int, text string, dst []editor.Token) ([]editor.Token, bool) {
	state, ready := h.stateOf(line)
	if !ready {
		return dst, false
	}
	if syntax.MarkdownFenced(state) {
		h.scratch, _ = h.tokenize(text, h.states[line], h.scratch[:0])
		return append(dst, h.scratch...), true
	}
	h.urlScratch = mdxmd.AppendMarkdownLineURLs(text, h.urlScratch[:0])
	if state == 0 && !markdownNeedsTokens(text) {
		if len(h.urlScratch) == 0 {
			return dst, true
		}
		base := [1]editor.Token{{End: len(text), Kind: editor.TokenText}}
		return overlayEditorURLTokens(dst, base[:], len(text), h.urlScratch, line, h.ctrl.hovered), true
	}
	h.baseScratch, _ = h.base.Tokenize(text, state, h.baseScratch[:0])
	h.scratch, h.styles, h.delimScratch = markdownInlineTokensScratch(h.baseScratch, text, h.styles, h.delimScratch, h.scratch[:0])
	if len(h.urlScratch) == 0 {
		return append(dst, h.scratch...), true
	}
	return overlayEditorURLTokens(dst, h.scratch, len(text), h.urlScratch, line, h.ctrl.hovered), true
}

type markdownInlineStyle uint8

const (
	mdStyleBold markdownInlineStyle = 1 << iota
	mdStyleItalic
	mdStyleCode
	mdStyleLink
	mdStyleStrike
	mdStyleUnlinked
)

type markdownInlineDelimiter struct {
	pos      int
	char     byte
	count    int
	canOpen  bool
	canClose bool
}

func markdownInlineTokensScratch(toks []editor.Token, text string, styles []markdownInlineStyle, delims []markdownInlineDelimiter, out []editor.Token) ([]editor.Token, []markdownInlineStyle, []markdownInlineDelimiter) {
	if cap(styles) < len(text) {
		styles = make([]markdownInlineStyle, len(text))
	} else {
		styles = styles[:len(text)]
		clear(styles)
	}
	delims = scanMarkdownInline(text, 0, len(text), styles, delims[:0])

	out = out[:0]
	pos := 0
	for _, tok := range toks {
		end := min(tok.End, len(text))
		if end <= pos {
			continue
		}
		if !markdownInlineKind(tok.Kind) {
			if tok.Kind == editor.TokenString {
				for i := pos; i < end; {
					kind := tok.Kind
					if styles[i]&mdStyleUnlinked != 0 {
						kind = editor.TokenText
					}
					j := i + 1
					for j < end {
						nextKind := tok.Kind
						if styles[j]&mdStyleUnlinked != 0 {
							nextKind = editor.TokenText
						}
						if nextKind != kind {
							break
						}
						j++
					}
					out = appendMarkdownToken(out, j, kind)
					i = j
				}
			} else {
				out = appendMarkdownToken(out, end, tok.Kind)
			}
			pos = end
			continue
		}
		for i := pos; i < end; {
			style := markdownBaseStyle(tok.Kind, styles[i]) | styles[i]
			j := i + 1
			for j < end && markdownBaseStyle(tok.Kind, styles[j])|styles[j] == style {
				j++
			}
			out = appendMarkdownToken(out, j, markdownKindOfStyle(style))
			i = j
		}
		pos = end
	}
	for i := pos; i < len(text); {
		style := styles[i]
		j := i + 1
		for j < len(text) && styles[j] == style {
			j++
		}
		out = appendMarkdownToken(out, j, markdownKindOfStyle(style))
		i = j
	}
	return out, styles, delims
}

func markdownInlineKind(k editor.TokenKind) bool {
	switch k {
	case editor.TokenText, editor.TokenEscape, editor.TokenStrong, editor.TokenEmphasis, editor.TokenLink, editor.TokenCode, editor.TokenDeleted:
		return true
	}
	return false
}

func markdownStyleOfKind(k editor.TokenKind) markdownInlineStyle {
	switch k {
	case editor.TokenLink:
		return mdStyleLink
	case editor.TokenCode:
		return mdStyleCode
	}
	return 0
}

func markdownBaseStyle(kind editor.TokenKind, style markdownInlineStyle) markdownInlineStyle {
	if style&mdStyleUnlinked != 0 {
		return 0
	}
	return markdownStyleOfKind(kind)
}

func markdownKindOfStyle(style markdownInlineStyle) editor.TokenKind {
	return editor.MarkdownToken(
		style&mdStyleBold != 0,
		style&mdStyleItalic != 0,
		style&mdStyleCode != 0,
		style&mdStyleLink != 0 && style&mdStyleUnlinked == 0,
		style&mdStyleStrike != 0,
	)
}

func appendMarkdownToken(out []editor.Token, end int, kind editor.TokenKind) []editor.Token {
	if n := len(out); n > 0 {
		if out[n-1].End >= end {
			return out
		}
		if out[n-1].Kind == kind {
			out[n-1].End = end
			return out
		}
	}
	return append(out, editor.Token{End: end, Kind: kind})
}

func scanMarkdownInline(text string, from, to int, styles []markdownInlineStyle, stack []markdownInlineDelimiter) []markdownInlineDelimiter {
	baseLen := len(stack)
	for i := from; i < to; {
		c := text[i]
		switch {
		case c == '\\':
			if i+1 < to && liveEscapable(text[i+1]) {
				i += 2
			} else {
				i++
			}
		case c == '`':
			run := 1
			for i+run < to && text[i+run] == '`' {
				run++
			}
			if end := markdownCodeSpanClose(text, i, run, to); end > 0 {
				applyMarkdownStyle(styles, i, end, mdStyleCode)
				i = end
			} else {
				i += run
			}
		case c == '<' && strings.HasPrefix(text[i:to], "<!--"):
			if end := strings.Index(text[i+4:to], "-->"); end >= 0 {
				i += 4 + end + 3
			} else {
				i = to
			}
		case c == '<':
			if end := markdownAngleEnd(text, i, to); end > i {
				i = end
			} else {
				i++
			}
		case c == '!' && i+1 < to && text[i+1] == '[' || c == '[':
			if labelEnd, next, hasDest, ok := markdownLinkAt(text, i, to); ok {
				if hasDest {
					applyMarkdownStyle(styles, i, labelEnd, mdStyleLink)
				} else {
					applyMarkdownStyle(styles, i, next, mdStyleUnlinked)
				}
				open := i
				if text[open] == '!' {
					open++
				}
				stack = scanMarkdownInline(text, open+1, labelEnd-1, styles, stack)
				i = next
			} else {
				open := i
				if text[open] == '!' {
					open++
				}
				if open+1 < to && text[open+1] == ']' {
					applyMarkdownStyle(styles, i, open+2, mdStyleUnlinked)
					i = open + 2
				} else {
					i++
				}
			}
		case c == 'h' && (strings.HasPrefix(text[i:to], "http://") || strings.HasPrefix(text[i:to], "https://")):
			j := i
			for j < to && text[j] != ' ' && text[j] != ')' && text[j] != '>' {
				j++
			}
			applyMarkdownStyle(styles, i, j, mdStyleLink)
			i = j
		case c == '*' || c == '_' || c == '~':
			run := 1
			for i+run < to && text[i+run] == c {
				run++
			}
			canOpen, canClose := markdownDelimiterFlanking(text, i, i+run, c, to)
			remaining := run
			if canClose {
				for remaining > 0 && len(stack) > baseLen {
					op := &stack[len(stack)-1]
					if op.char != c || op.count == 0 {
						break
					}
					use := 1
					if c == '~' {
						if op.count != remaining {
							break
						}
						use = op.count
					} else if op.count >= 2 && remaining >= 2 {
						use = 2
					}
					if (op.canClose || canOpen) && (op.count+remaining)%3 == 0 && (op.count%3 != 0 || remaining%3 != 0) {
						break
					}
					style := mdStyleItalic
					if c == '~' {
						style = mdStyleStrike
					} else if use == 2 {
						style = mdStyleBold
					}
					applyMarkdownStyle(styles, op.pos, i+run, style)
					op.count -= use
					remaining -= use
					if op.count == 0 {
						stack = stack[:len(stack)-1]
					}
				}
			}
			if remaining > 0 && canOpen {
				stack = append(stack, markdownInlineDelimiter{pos: i, char: c, count: remaining, canOpen: true, canClose: canClose})
			}
			i += run
		default:
			i++
		}
	}
	return stack[:baseLen]
}

func markdownDelimiterFlanking(text string, start, end int, c byte, to int) (canOpen, canClose bool) {
	before := rune('\n')
	if start > 0 {
		before, _ = utf8.DecodeLastRuneInString(text[:start])
	}
	after := rune('\n')
	if end < to {
		after, _ = utf8.DecodeRuneInString(text[end:])
	}
	afterSpace, afterPunct := markdownSpace(after), markdownPunct(after)
	beforeSpace, beforePunct := markdownSpace(before), markdownPunct(before)
	left := !afterSpace && (!afterPunct || beforeSpace || beforePunct)
	right := !beforeSpace && (!beforePunct || afterSpace || afterPunct)
	if (c == '*' || c == '~' && end-start > 1) && (markdownCJK(before) || markdownCJK(after)) {
		left, right = !afterSpace, !beforeSpace
	}
	switch c {
	case '_':
		return left && (!right || beforePunct), right && (!left || afterPunct)
	case '~':
		if end-start == 1 && markdownAlnum(before) && markdownAlnum(after) {
			return false, false
		}
	}
	return left, right
}

func markdownSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || unicode.Is(unicode.Zs, r)
}

func markdownPunct(r rune) bool {
	if r < utf8.RuneSelf {
		return liveEscapable(byte(r))
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func markdownCJK(r rune) bool {
	if r < 0x2E80 {
		return r >= 0x2018 && r <= 0x201F
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		r >= 0x3000 && r <= 0x303F ||
		r >= 0xFF00 && r <= 0xFFEF
}

func markdownAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func applyMarkdownStyle(styles []markdownInlineStyle, start, end int, style markdownInlineStyle) {
	start = max(0, start)
	end = min(len(styles), end)
	for i := start; i < end; i++ {
		styles[i] |= style
	}
}

func markdownCodeSpanClose(text string, start, run, to int) int {
	for i := start + run; i < to; {
		if text[i] != '`' {
			i++
			continue
		}
		n := 1
		for i+n < to && text[i+n] == '`' {
			n++
		}
		if n == run {
			return i + n
		}
		i += n
	}
	return -1
}

func markdownAngleEnd(text string, start, to int) int {
	if start+1 >= to {
		return -1
	}
	next := text[start+1]
	if next != '/' && next != '!' && !(next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z') {
		return -1
	}
	for i := start + 1; i < to; i++ {
		if text[i] == '>' {
			return i + 1
		}
	}
	return -1
}

func markdownLinkAt(text string, i, to int) (labelEnd, next int, hasDest, ok bool) {
	open := i
	if text[i] == '!' {
		open++
	}
	close := markdownBracketClose(text, open, to)
	if close < 0 || close+1 >= to {
		return 0, 0, false, false
	}
	after := close + 1
	var end int
	hasDest = false
	switch text[after] {
	case '(':
		end = markdownParenClose(text, after, to)
		hasDest = end >= 0 && strings.TrimSpace(text[after+1:end]) != ""
	case '[':
		end = markdownBracketClose(text, after, to)
		hasDest = end >= 0
	default:
		return 0, 0, false, false
	}
	if end < 0 {
		return 0, 0, false, false
	}
	return close + 1, end + 1, hasDest, true
}

func markdownBracketClose(text string, open, to int) int {
	depth := 1
	for i := open + 1; i < to; i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			run := 1
			for i+run < to && text[i+run] == '`' {
				run++
			}
			if end := markdownCodeSpanClose(text, i, run, to); end > 0 {
				i = end - 1
			} else {
				i += run - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func markdownParenClose(text string, open, to int) int {
	depth := 1
	for i := open + 1; i < to; i++ {
		switch text[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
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
