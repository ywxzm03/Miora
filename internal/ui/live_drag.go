package ui

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

func (l *liveReader) dragHandlePointer(lines liveLines, at int, ev ui.PointerEvent) {
	if ev.Button != 0 {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if l.st.ReadOnly {
			return
		}
		y := l.lineY(lines.first) + ev.Y
		l.beginBlockDrag(lines, at, y, false)
		l.drag.windowTop = ev.Window.Y - y
	case ui.PointerMove:
		l.moveBlockDrag(ev.Window.Y - l.drag.windowTop)
	case ui.PointerRelease:
		l.endBlockDrag(ev.Window.Y-l.drag.windowTop, false)
	case ui.PointerCancel:
		l.endBlockDrag(0, true)
	}
}

func (l *liveReader) quotePointer(ev editor.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	switch ev.Kind {
	case editor.InputPointerDown:
		if l.st.ReadOnly || ev.Mods != 0 || len(l.projection.quotes) == 0 {
			return false
		}
		line := l.lineAtY(ev.Y)
		for _, candidate := range [...]int{line, line - 1, line + 1} {
			quote, ok := l.projection.quoteAt(candidate)
			if !ok {
				continue
			}
			rail := l.quoteRail(quote)
			rail.X -= 2
			rail.W += 4
			if !rail.Contains(ui.Point{X: ev.X, Y: ev.Y}) {
				continue
			}
			snap := l.st.Buffer.Snapshot()
			at := min(max(line, quote.first), quote.last)
			prefix, _, _ := quoteLineContent(snap.Line(at))
			l.beginBlockDrag(quote.liveLines, snap.LineStart(at)+len(prefix), ev.Y, true)
			return true
		}
	case editor.InputPointerMove:
		if l.drag.active && l.drag.quote {
			l.moveBlockDrag(ev.Y)
			return true
		}
	case editor.InputPointerUp:
		if l.drag.active && l.drag.quote {
			l.endBlockDrag(ev.Y, ev.Canceled)
			return true
		}
	}
	return false
}

func (l *liveReader) beginBlockDrag(from liveLines, at int, y float32, quote bool) {
	l.drag = liveBlockDrag{
		active: true, quote: quote, from: from, fromOffset: at, targetLine: from.first,
		pressY: y, version: l.st.Buffer.Version(),
	}
}

func (l *liveReader) dragLineAt(y float32) int {
	if delta := y - l.drag.pressY; -liveBlockDragSlop < delta && delta < liveBlockDragSlop {
		return l.drag.from.first
	}
	return l.lineAtY(y)
}

func (l *liveReader) moveBlockDrag(y float32) {
	if l.drag.active {
		if target := l.dragLineAt(y); target != l.drag.targetLine {
			l.drag.targetLine = target
			l.invalidateDrag()
		}
	}
}

func (l *liveReader) endBlockDrag(y float32, canceled bool) {
	if !l.drag.active {
		return
	}
	l.drag.active = false
	l.invalidateDrag()
	if canceled || l.drag.version != l.st.Buffer.Version() {
		return
	}
	line := l.dragLineAt(y)
	if l.drag.from.contains(line) {
		l.st.Select(l.drag.fromOffset, l.drag.fromOffset)
		l.st.Refresh()
		return
	}
	target := l.dropLines(line)
	l.reorderBlocks(l.drag.from.first, l.drag.from.last, target.first, target.last)
}

func (l *liveReader) dropLines(line int) liveLines {
	if quote, ok := l.projection.quoteAt(line); ok {
		return quote.liveLines
	}
	if code, ok := l.projection.codeAtLine(l.st.Buffer.Snapshot(), line); ok {
		return code
	}
	return liveLines{line, line}
}

func (l *liveReader) invalidateDrag() {
	if l.dragSignal != nil {
		l.dragSignal.Set(l.dragSignal.Peek() + 1)
	}
}

func (l *liveReader) lineAtY(y float32) int {
	first, last := l.st.VisibleLines()
	last = min(last, l.st.Buffer.LineCount()-1)
	if first >= last {
		return max(first, 0)
	}
	scrollY := l.st.ScrollY()
	return first + sort.Search(last-first, func(i int) bool {
		return l.st.LineTop(first+i+1) > scrollY+float64(y)
	})
}

func (l *liveReader) reorderBlocks(fromFirst, fromLast, targetFirst, targetLast int) {
	snap := l.st.Buffer.Snapshot()
	snapFirst, snapLast := min(fromFirst, targetFirst), max(fromLast, targetLast)
	if fromFirst > fromLast || targetFirst > targetLast ||
		fromFirst <= targetLast && targetFirst <= fromLast {
		return
	}
	first, last := snapFirst, snapLast
	start := snap.LineStart(first)
	end := snap.LineEnd(last)
	if last+1 < snap.LineCount() {
		end = snap.LineStart(last + 1)
	}
	lines := strings.Split(snap.Slice(start, end), "\n")
	fromAt, fromTo := fromFirst-first, fromLast-first+1
	targetAt, targetTo := targetFirst-first, targetLast-first+1
	fromLines := append([]string(nil), lines[fromAt:fromTo]...)
	targetLines := append([]string(nil), lines[targetAt:targetTo]...)
	var reordered []string
	if fromFirst < targetFirst {
		reordered = append(reordered, lines[:fromAt]...)
		reordered = append(reordered, targetLines...)
		reordered = append(reordered, lines[fromTo:targetAt]...)
		reordered = append(reordered, fromLines...)
		reordered = append(reordered, lines[targetTo:]...)
	} else {
		reordered = append(reordered, lines[:targetAt]...)
		reordered = append(reordered, fromLines...)
		reordered = append(reordered, lines[targetTo:fromAt]...)
		reordered = append(reordered, targetLines...)
		reordered = append(reordered, lines[fromTo:]...)
	}
	before := l.captureOrderedListStarts(snap, snapFirst, snapLast, true)
	l.st.Buffer.Transact(func() {
		l.st.ReplaceRange(start, end, strings.Join(reordered, "\n"), start)
		l.renumberOrderedListsAt(snapFirst, snapLast, before)
	})
	l.st.Refresh()
}

func (l *liveReader) drawDragLine(p *ui.Painter, bounds ui.Rect) {
	if !l.drag.active || l.drag.from.contains(l.drag.targetLine) {
		return
	}
	target := l.dropLines(l.drag.targetLine)
	y := bounds.Y + l.lineBottom(target.last)
	if target.first < l.drag.from.first {
		y = bounds.Y + l.lineY(target.first)
	}
	p.Clip(bounds, 0, func() {
		p.Fill(
			ui.Rect{X: bounds.X + 12, Y: y - 1.5, W: bounds.W - 24, H: 3},
			ld("#8CC8FF", "#60A5FA"),
			1.5,
		)
	})
}
