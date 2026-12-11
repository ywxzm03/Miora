package ui

import (
	"slices"
	"sort"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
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

// markdownURLController coordinates Edit-mode Markdown URL black/light-blue
// token highlighting, underline painting, and Cmd/Ctrl+hover/click interactions.
type markdownURLController struct {
	ed       *editor.State
	baseLang *editor.Language
	openURL  func(string)

	el         ui.Element
	invalidate func()
	hl         *markdownEditorHighlighter

	hovered     editorURLHover
	lastPointer ui.Point
	pointerIn   bool

	// Cached start-of-line lexer states reused across hover language swaps.
	cachedVersion uint64
	cachedStates  []uint64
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
	c.ed.Buffer.SetLanguage(c.language())
	c.ed.OnInput = c.handleInput
}

func (c *markdownURLController) detach() {
	if c.ed.OnInput != nil {
		c.ed.OnInput = nil
	}
	c.pointerIn = false
	c.hovered = editorURLHover{}
}

func (c *markdownURLController) language() *editor.Language {
	lang := *c.baseLang
	lang.Tokenizer = editor.HighlighterFunc(func(text editor.Snapshot, invalidate func()) editor.Highlighter {
		h := &markdownEditorHighlighter{
			ctrl: c,
			base: c.baseLang.Tokenizer,
			text: text,
		}
		if c.cachedVersion == text.Version() && len(c.cachedStates) > 0 {
			h.states = c.cachedStates
		} else {
			h.states = []uint64{0}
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
	if c.isLineFenced(line) {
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
	if c.hl != nil {
		c.cachedVersion = c.hl.text.Version()
		c.cachedStates = c.hl.states
	}
	c.ed.Buffer.SetLanguage(c.language())
	if c.invalidate != nil {
		c.invalidate()
	}
	if c.el.Valid() {
		c.el.Relayout()
		c.el.Repaint()
	}
}

func (c *markdownURLController) isLineFenced(line int) bool {
	if c.hl == nil {
		return false
	}
	return syntax.MarkdownFenced(c.hl.stateOf(line))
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
			if c.isLineFenced(line) {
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
	ctrl    *markdownURLController
	base    editor.Tokenizer
	text    editor.Snapshot
	states  []uint64
	scratch []editor.Token
}

func (h *markdownEditorHighlighter) Edit(old, next editor.Snapshot, changes []editor.Change) {
	h.text = next
	if len(changes) > 0 {
		minLine := next.LineCount()
		for _, ch := range changes {
			if l := next.LineOf(ch.NewStart); l < minLine {
				minLine = l
			}
		}
		if minLine+1 < len(h.states) {
			h.states = h.states[:minLine+1]
		}
		h.ctrl.hovered = editorURLHover{}
	}
	if len(h.states) == 0 {
		h.states = append(h.states, 0)
	}
}

func (h *markdownEditorHighlighter) Highlight(last int, budget time.Duration) bool {
	n := h.text.LineCount()
	if n == 0 {
		return true
	}
	last = min(last, n-1)
	if len(h.states) > n {
		h.states = h.states[:n]
	}
	if len(h.states) == 0 {
		h.states = append(h.states, 0)
	}
	start := time.Now()
	for len(h.states) <= last {
		i := len(h.states) - 1
		if i > 0 && i&63 == 0 && time.Since(start) > budget {
			return false
		}
		var next uint64
		h.scratch, next = h.base.Tokenize(h.text.Line(i), h.states[i], h.scratch[:0])
		h.states = append(h.states, next)
	}
	return true
}

func (h *markdownEditorHighlighter) stateOf(line int) uint64 {
	if line < 0 {
		return 0
	}
	n := h.text.LineCount()
	if line >= n {
		return 0
	}
	if len(h.states) == 0 {
		h.states = append(h.states, 0)
	}
	for len(h.states) <= line {
		i := len(h.states) - 1
		var next uint64
		h.scratch, next = h.base.Tokenize(h.text.Line(i), h.states[i], h.scratch[:0])
		h.states = append(h.states, next)
	}
	return h.states[line]
}

func (h *markdownEditorHighlighter) Tokens(line int, text string, dst []editor.Token) ([]editor.Token, bool) {
	state := h.stateOf(line)
	h.scratch, _ = h.base.Tokenize(text, state, h.scratch[:0])
	if syntax.MarkdownFenced(state) {
		return append(dst, h.scratch...), true
	}
	urls := mdxmd.FindMarkdownLineURLs(text)
	if len(urls) == 0 {
		return append(dst, h.scratch...), true
	}
	return overlayEditorURLTokens(dst, h.scratch, len(text), urls, line, h.ctrl.hovered), true
}

func overlayEditorURLTokens(dst, base []editor.Token, lineLen int, urls []mdxmd.EditorURLSpan, line int, hovered editorURLHover) []editor.Token {
	emit := func(end int, kind editor.TokenKind) {
		if end <= 0 {
			return
		}
		if n := len(dst); n > 0 {
			if end <= dst[n-1].End {
				return
			}
			if dst[n-1].Kind == kind {
				dst[n-1].End = end
				return
			}
		}
		dst = append(dst, editor.Token{End: end, Kind: kind})
	}

	// Ensure base covers the entire line so byte ranges stay contiguous.
	if len(base) == 0 || base[len(base)-1].End < lineLen {
		base = append(slices.Clone(base), editor.Token{End: lineLen, Kind: editor.TokenText})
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
				emit(tokEnd, tok.Kind)
				pos = tokEnd
				break
			}
			u := urls[uIdx]
			if pos < u.Start {
				emit(u.Start, tok.Kind)
				pos = u.Start
			}
			segEnd := min(u.End, tokEnd)
			kind := editor.TokenVariable
			if hovered.matches(line, u) {
				kind = editor.TokenInvalid
			}
			emit(segEnd, kind)
			pos = segEnd
		}
	}
	return dst
}
