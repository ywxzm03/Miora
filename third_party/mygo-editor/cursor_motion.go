package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// cursorMotion keeps the newest bar caret's transition between two laid
// out positions. Rects are in text content coordinates, before scrolling.
type cursorMotion struct {
	from, to  ui.Rect
	startAt   time.Time
	animation ui.Animation
	// previous is the last settled target, used when a new move begins.
	previous     ui.Rect
	previousHead int
	known        bool
	previousOK   bool
	active       bool
}

// mountCursorMotion keeps the window requesting frames until the caret settles,
// even when an intermediate frame reuses the last drawing.
func (ed *editor) mountCursorMotion() {
	ed.cursorFrames = ui.OnFrame(func(f ui.Frame) bool {
		ed.overlay.Repaint()
		return ed.cursorMove.moving(f.Now)
	})
	ed.cursorFrames.Stop()
}

// updateCursorMotion starts or redirects the smooth caret after layout
// has put the newest selection in its current row.
func (ed *editor) updateCursorMotion() {
	m := &ed.cursorMove
	motion := ed.o.cursorMotion
	if motion == nil || motion.Duration <= 0 || ed.o.cursorShape != CursorBar ||
		!ed.focused || ed.c.Preferences().ReduceMotion {
		*m = cursorMotion{}
		return
	}
	head := ed.view.afterCaretReplacement(ed.primary().head)
	target, ok := ed.caretRect(head)
	if ok {
		target.X--
	}

	if m.known && (m.previousHead != head || m.previous.H != target.H) {
		from := m.previous
		if m.moving(ed.frameNow) {
			from = m.rect(ed.frameNow)
		}
		m.active = m.previousOK && ok && from != target
		if m.active {
			m.from, m.to = from, target
			m.startAt = ed.frameNow
			m.animation = *motion
			ed.cursorFrames.Start()
		}
	}

	m.known = true
	m.previousHead = head
	m.previousOK = ok
	if ok {
		m.previous = target
	}
}

func (m *cursorMotion) moving(now time.Time) bool {
	return m.active && m.animation.Duration > 0 &&
		now.Sub(m.startAt) < m.animation.Duration
}

func (m *cursorMotion) rect(now time.Time) ui.Rect {
	progress := float32(0)
	elapsed := now.Sub(m.startAt)
	if elapsed >= m.animation.Duration {
		progress = 1
	} else if elapsed > 0 {
		progress = float32(elapsed) / float32(m.animation.Duration)
		ease := m.animation.Ease
		if ease == nil {
			ease = ui.EaseOut
		}
		progress = ease(progress)
	}
	return ui.Rect{
		X: m.from.X + (m.to.X-m.from.X)*progress,
		Y: m.from.Y + (m.to.Y-m.from.Y)*progress,
		W: m.from.W + (m.to.W-m.from.W)*progress,
		H: m.from.H + (m.to.H-m.from.H)*progress,
	}
}
