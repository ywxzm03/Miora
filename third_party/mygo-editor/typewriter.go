package editor

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// scrollMotion eases the view toward an offset.
type scrollMotion struct {
	from, to float64
	startAt  time.Time
	duration time.Duration
	ease     func(float32) float32
	active   bool
}

func (m *scrollMotion) start(from, to float64, now time.Time, duration time.Duration, ease func(float32) float32) {
	m.from, m.to = from, to
	m.startAt, m.duration, m.ease = now, duration, ease
	m.active = true
}

func (m *scrollMotion) at(now time.Time) (float64, bool) {
	if !m.active {
		return m.to, false
	}
	if m.duration <= 0 {
		return m.to, false
	}
	elapsed := now.Sub(m.startAt)
	if elapsed <= 0 {
		return m.from, true
	}
	if elapsed >= m.duration {
		return m.to, false
	}
	progress := float32(elapsed) / float32(m.duration)
	if m.ease != nil {
		progress = m.ease(progress)
	}
	return m.from + (m.to-m.from)*float64(progress), true
}

// mountTypewriterScroll keeps the window requesting frames while the view
// eases toward the centered caret.
func (ed *editor) mountTypewriterScroll() {
	ed.typewriterFrames = ui.OnFrame(ed.stepTypewriter)
	ed.typewriterFrames.Stop()
}

// stepTypewriter advances the centered view and reports whether it moves.
func (ed *editor) stepTypewriter(f ui.Frame) bool {
	m := &ed.typewriterScroll
	if !m.active || ed.c == nil || !ed.o.typewriter || ed.typewriterFree {
		m.active = false
		return false
	}
	if ed.c.Preferences().ReduceMotion {
		m.active = false
		ed.settleTypewriterScroll(m.to)
		return false
	}
	y, moving := m.at(f.Now)
	ed.settleTypewriterScroll(y)
	if !moving {
		m.active = false
		ed.settleTypewriterScroll(m.to)
		return false
	}
	return true
}

// settleTypewriterScroll puts the view at y and lays its rows out there.
func (ed *editor) settleTypewriterScroll(y float64) {
	before := ed.scrollY
	ed.applyScroll(y)
	if ed.scrollY != before {
		ed.root.Relayout()
	}
}

// centerTypewriter eases the caret's center to the middle of the view.
func (ed *editor) centerTypewriter() {
	if ed.c == nil || !ed.o.typewriter || ed.o.fitContent || ed.viewH <= 0 {
		return
	}
	resume := ed.typewriterFree
	ed.typewriterFree = false
	target, ok := ed.typewriterTarget()
	if !ok {
		return
	}
	m := &ed.typewriterScroll
	if ed.c.Preferences().ReduceMotion {
		m.active = false
		ed.applyScroll(target)
		return
	}
	if m.active {
		if math.Abs(m.to-target) < 0.5 {
			return
		}
	} else if math.Abs(ed.scrollY-target) < 0.5 {
		ed.applyScroll(target)
		return
	}
	now := ed.frameNow
	if now.IsZero() {
		now = ed.now()
	}
	duration, ease := ed.typewriterAnimation()
	if resume {
		// Ease back gently after a manual scroll or click.
		duration = 500 * time.Millisecond
	}
	m.start(ed.scrollY, target, now, duration, ease)
	if ed.typewriterFrames != nil {
		ed.typewriterFrames.Start()
	}
}

func (ed *editor) typewriterTarget() (float64, bool) {
	if ed.viewH <= 0 {
		return 0, false
	}
	cr, ok := ed.caretRect(ed.primary().head)
	if !ok {
		return 0, false
	}
	target := float64(cr.Y) + float64(cr.H)/2 - float64(ed.viewH)/2
	low, high := ed.scrollBounds()
	return max(low, min(target, high)), true
}

// typewriterAnimation follows the caret's own easing so the caret and its
// line move together.
func (ed *editor) typewriterAnimation() (time.Duration, func(float32) float32) {
	if m := ed.o.cursorMotion; m != nil && m.Duration > 0 {
		return m.Duration, m.Ease
	}
	return 180 * time.Millisecond, ui.EaseOut
}

// placeTypewriter follows a mode change or a layout shift that moves the
// caret. A manual scroll or click pauses it until the next caret reveal.
func (ed *editor) placeTypewriter() {
	on := ed.o.typewriter && !ed.o.fitContent
	if !on {
		if !ed.typewriterOn && !ed.typewriterScroll.active {
			return
		}
		ed.typewriterOn = false
		ed.typewriterScroll.active = false
		if ed.typewriterFrames != nil {
			ed.typewriterFrames.Stop()
		}
		low, high := ed.scrollBounds()
		ed.applyScroll(max(low, min(ed.scrollY, high)))
		return
	}
	if !ed.typewriterOn {
		ed.typewriterOn = true
		ed.typewriterFree = false
		ed.centerTypewriter()
		return
	}
	if !ed.typewriterFree {
		ed.centerTypewriter()
	}
}
