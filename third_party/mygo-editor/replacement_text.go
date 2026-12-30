package editor

import (
	"slices"
	"sort"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ReplacementText displays a source range with its own text layout, while
// the editor continues to handle caret movement, selection and input.
type ReplacementText struct {
	Layout         *text.Layout
	InsetX, InsetY float32
	Color          style.Color
	// Spans paints styled text over Layout, as the rendered Markdown.
	Spans []ui.Span
	// ContentDrawsText leaves drawing to the hosted replacement while keeping
	// caret and selection geometry in the editor.
	ContentDrawsText bool
	// SourceOffsets maps each Layout caret boundary to a source byte
	// offset relative to the replacement's start.
	SourceOffsets []int
}

func sameReplacementText(a, b *ReplacementText) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Layout == b.Layout && a.InsetX == b.InsetX && a.InsetY == b.InsetY &&
		a.Color == b.Color && a.ContentDrawsText == b.ContentDrawsText && sameReplacementSpans(a.Spans, b.Spans) &&
		slices.Equal(a.SourceOffsets, b.SourceOffsets)
}

func sameReplacementSpans(a, b []ui.Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Text != b[i].Text || a[i].Style != b[i].Style ||
			a[i].ObjectWidth != b[i].ObjectWidth ||
			a[i].ObjectHeight != b[i].ObjectHeight ||
			a[i].ObjectDescent != b[i].ObjectDescent {
			return false
		}
	}
	return true
}

func (t *ReplacementText) displayIndex(sourceOffset int) int {
	if len(t.SourceOffsets) == 0 {
		return 0
	}
	index := sort.SearchInts(t.SourceOffsets, sourceOffset)
	return min(index, len(t.SourceOffsets)-1)
}

func (t *ReplacementText) sourceOffset(index int) int {
	index = max(0, min(index, len(t.SourceOffsets)-1))
	return t.SourceOffsets[index]
}

func (ed *editor) editableCaret(l *lineLayout, line, off int) (ui.Rect, bool) {
	v := &ed.view
	if !v.editableRepls {
		return ui.Rect{}, false
	}
	i := sort.Search(len(v.repls), func(i int) bool { return v.repls[i].end >= off })
	for k := i; k < len(v.repls); k++ {
		sr := v.repls[k]
		if sr.start > off {
			break
		}
		if sr.extra == 0 {
			continue
		}
		r := v.replAt(k)
		editable := r.Editable
		if editable == nil || r.Start < l.start {
			continue
		}
		d := l.toDisp(r.Start-l.start, false)
		ri := l.rowOf(d, false)
		index := utf8.RuneCountInString(l.text[r.Start-l.start : off-l.start])
		if len(editable.SourceOffsets) > 0 {
			index = editable.displayIndex(off - r.Start)
		}
		x, y, h := editable.Layout.CaretAt(text.CaretPosition{Index: index})
		height := ed.caretHeight(h, l.ascent, l.descent)
		return ui.Rect{
			X: v.xOf(l, &l.rows[ri], d) + editable.InsetX + x,
			Y: float32(ed.rowTop(line)) + float32(ri)*l.rowHeight + editable.InsetY + y + (h-height)/2,
			W: 2, H: height,
		}, true
	}
	return ui.Rect{}, false
}

func (ed *editor) editableOffset(l *lineLayout, line int, x float32, y float64) (int, bool) {
	v := &ed.view
	if !v.editableRepls && !v.matchLayoutRepls {
		return 0, false
	}
	if ls, ok := v.lineStyle(line); ok && ls.ClipWidth > 0 && (x < ls.ClipLeft || x >= ls.ClipLeft+ls.ClipWidth) {
		return 0, false
	}
	var foundOff int
	var found bool
	v.forEachExtraReplIn(l.start, l.start+len(l.text), func(r *Replacement) bool {
		textBox := r.Editable
		if textBox == nil {
			textBox = r.MatchLayout
		}
		if textBox == nil || r.Start < l.start || r.End > l.start+len(l.text) {
			return true
		}
		d := l.toDisp(r.Start-l.start, false)
		ri := l.rowOf(d, false)
		left := v.xOf(l, &l.rows[ri], d)
		top := ed.rowTop(line) + float64(ri)*float64(l.rowHeight)
		if x < left || x >= left+r.Width || y < top || y >= top+float64(l.rowHeight) {
			return true
		}
		pos := textBox.Layout.PositionAt(x-left-textBox.InsetX, float32(y-top)-textBox.InsetY)
		if len(textBox.SourceOffsets) > 0 {
			foundOff, found = r.Start+textBox.sourceOffset(pos.Index), true
			return false
		}
		for i := range l.text[r.Start-l.start : r.End-l.start] {
			if pos.Index == 0 {
				foundOff, found = r.Start+i, true
				return false
			}
			pos.Index--
		}
		foundOff, found = r.End, true
		return false
	})
	return foundOff, found
}

func (ed *editor) paintEditableReplacements(p *ui.Painter, f *frame, l *lineLayout, ri int, ox, y float32, selection style.Color) {
	v := &ed.view
	if !v.editableRepls && !(v.matchLayoutRepls && len(f.matches) > 0) {
		return
	}
	ct := ed.theme
	v.forEachExtraReplIn(l.start, l.start+len(l.text), func(r *Replacement) bool {
		box := r.Editable
		if box == nil {
			if len(f.matches) == 0 {
				return true
			}
			box = r.MatchLayout
		}
		if box == nil || r.Start < l.start || r.End > l.start+len(l.text) {
			return true
		}
		d := l.toDisp(r.Start-l.start, false)
		if l.rowOf(d, false) != ri {
			return true
		}
		left := ox + v.xOf(l, &l.rows[ri], d)
		x, top := left+box.InsetX, y+box.InsetY
		source := l.text[r.Start-l.start : r.End-l.start]
		displayRange := func(a, b int) (int, int) {
			if len(box.SourceOffsets) > 0 {
				return box.displayIndex(a - r.Start), box.displayIndex(b - r.Start)
			}
			return utf8.RuneCountInString(source[:a-r.Start]), utf8.RuneCountInString(source[:b-r.Start])
		}
		paintMatch := func(m diffRange, fill, border style.Color) {
			a, b := max(r.Start, m.start), min(r.End, m.end)
			if a >= b {
				return
			}
			from, to := displayRange(a, b)
			for _, rc := range box.Layout.Selection(from, to) {
				rect := ui.Rect{X: x + rc.X, Y: top + rc.Y, W: rc.W, H: rc.H}
				if fill.A > 0 {
					p.Fill(rect, fill, 2)
				}
				if border.A > 0 {
					p.Border(rect, border, 1, 2)
				}
			}
		}
		p.Clip(ui.Rect{X: left, Y: y, W: r.Width, H: l.rowHeight}, 0, func() {
			hasCurrent := false
			for _, m := range f.matches {
				if m.end <= r.Start || m.start >= r.End {
					continue
				}
				if m == f.current {
					hasCurrent = true
					continue
				}
				paintMatch(m, ct.Match, ct.MatchBorder)
			}
			if hasCurrent {
				paintMatch(f.current, ct.CurrentMatch, ct.CurrentMatchBorder)
			}
			editable := r.Editable
			if editable == nil {
				return
			}
			for _, s := range ed.sels {
				if ed.find.open && f.current.end > f.current.start && s.start() == f.current.start && s.end() == f.current.end {
					continue
				}
				a, b := max(r.Start, s.start()), min(r.End, s.end())
				if a < b {
					from, to := displayRange(a, b)
					for _, rc := range editable.Layout.Selection(from, to) {
						p.Fill(ui.Rect{X: x + rc.X, Y: top + rc.Y, W: rc.W, H: rc.H}, selection, 2)
					}
				}
			}
			if !editable.ContentDrawsText {
				if len(editable.Spans) > 0 {
					p.TextSpans(editable.Layout, editable.Spans, x, top, editable.Color)
				} else {
					p.Text(editable.Layout, x, top, editable.Color)
				}
			}
			for _, m := range ed.marked {
				a, b := max(r.Start, m.Start), min(r.End, m.End)
				if a < b {
					from, to := displayRange(a, b)
					for _, rc := range editable.Layout.Selection(from, to) {
						p.Fill(ui.Rect{X: x + rc.X, Y: top + rc.Y + rc.H - 1, W: rc.W, H: 1}, editable.Color, 0)
					}
				}
			}
		})
		return true
	})
}
