package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	edgeHold            = 20 * time.Millisecond
	edgePullGain        = 0.55
	edgeRestDistance    = 0.5
	edgeSampleInterval  = 4 * time.Millisecond
	edgeDecay           = 20.0 / 1.6
	edgeVelocityGain    = 0.31
	edgeVelocityWindow  = 100 * time.Millisecond
	readerWheelDuration = 150 * time.Millisecond
)

type readerScrollMetrics struct {
	y, minY, maxY, height float32
}

type readerEdge struct {
	pull         float32
	releaseAt    time.Time
	releaseSpeed float64
	lastScrollAt time.Time
	momentumHit  bool
}

// readerWheelGlide 将鼠标滚轮的一格分摊到多帧，连续滚轮会累加到同一落点
type readerWheelGlide struct {
	start    time.Time
	target   float32
	distance float32
	last     float32
	active   bool
}

// add 从当前缓动位置接上新的滚轮位移
func (g *readerWheelGlide) add(now time.Time, y, dy float32) {
	if dy == 0 {
		return
	}
	if !g.active {
		g.start = now
		g.target = y + dy
		g.distance = dy
		g.last = y
		g.active = true
		return
	}
	g.shifted(y)
	from := g.target - g.distance*(1-g.eased(now))
	if (g.target-from)*dy < 0 {
		from = y
		g.target = y
	}
	g.start = now
	g.target += dy
	g.distance = g.target - from
	g.last = y
}

// step 返回本帧应到的位置，以及缓动是否还要继续
func (g *readerWheelGlide) step(now time.Time, y float32) (float32, bool) {
	if !g.active {
		return y, false
	}
	g.shifted(y)
	eased := g.eased(now)
	if eased >= 1 {
		return g.target, false
	}
	return g.target - g.distance*(1-eased), true
}

// settle 记录实际落点，边界夹紧时不会被下一帧的缓动覆盖
func (g *readerWheelGlide) settle(y float32, active bool) {
	g.last = y
	g.active = active
}

// finish 结束缓动并返回最终落点
func (g *readerWheelGlide) finish(y float32) float32 {
	if !g.active {
		return y
	}
	g.shifted(y)
	g.active = false
	return g.target
}

func (g *readerWheelGlide) shifted(y float32) {
	if !g.active {
		return
	}
	g.target += y - g.last
	g.last = y
}

func (g *readerWheelGlide) eased(now time.Time) float32 {
	elapsed := now.Sub(g.start)
	if elapsed >= readerWheelDuration {
		return 1
	}
	fraction := float32(max(elapsed, 0)) / float32(readerWheelDuration)
	return 1 - (1-fraction)*(1-fraction)*(1-fraction)
}

// accept 保持逻辑滚动范围，只将越界的位移交给回弹动画
func (e *readerEdge) accept(ev ui.ScrollEvent, now time.Time, m readerScrollMetrics) (float32, bool) {
	if ev.DY == 0 || ev.Mods&ui.Shift != 0 || m.maxY <= m.minY {
		return m.y, false
	}
	interval := now.Sub(e.lastScrollAt)
	e.lastScrollAt = now
	var held float32
	if !ev.Momentum && e.atEdge(m) {
		held = e.visiblePull(now, m.height)
	}
	next := m.y + ev.DY - held
	position := min(m.maxY, max(m.minY, next))
	excess := position - next
	if excess == 0 {
		e.pull = 0
		e.momentumHit = false
		return position, held != 0 || position != m.y
	}
	if ev.Momentum && position == m.y {
		if e.momentumHit {
			return m.y, false
		}
		if e.atEdge(m) {
			excess = e.visiblePull(now, m.height)
		}
	}
	e.pull = excess
	e.momentumHit = ev.Momentum
	e.releaseAt = now
	e.releaseSpeed = 0
	if interval > 0 && interval < edgeVelocityWindow && ev.DY*excess < 0 {
		e.releaseSpeed = math.Abs(float64(ev.DY)) / max(interval, edgeSampleInterval).Seconds()
	}
	if !ev.Momentum {
		e.releaseAt = e.releaseAt.Add(edgeHold)
	}
	return position, true
}

func (e *readerEdge) atEdge(m readerScrollMetrics) bool {
	return e.pull > 0 && m.y == m.minY || e.pull < 0 && m.y == m.maxY
}

func (e *readerEdge) offset(now time.Time, m readerScrollMetrics, reduceMotion bool) float32 {
	if reduceMotion || !e.atEdge(m) {
		e.pull = 0
		return 0
	}
	elapsed := max(0, now.Sub(e.releaseAt).Seconds())
	distance := e.displacement(elapsed, m.height)
	if elapsed >= 1/edgeDecay && math.Abs(distance) < edgeRestDistance {
		e.pull = 0
		return 0
	}
	return float32(distance)
}

func (e *readerEdge) displacement(seconds float64, height float32) float64 {
	depth := float64(height)
	scaled := float64(e.pull) * edgePullGain
	stretch := scaled / (1 + math.Abs(scaled)/depth)
	speed := min(e.releaseSpeed*edgeVelocityGain, edgeDecay*depth)
	return (stretch + math.Copysign(speed*seconds, stretch)) * math.Exp(-edgeDecay*seconds)
}

func (e *readerEdge) visiblePull(now time.Time, height float32) float32 {
	elapsed := now.Sub(e.releaseAt).Seconds()
	if elapsed <= 0 {
		return e.pull
	}
	stretch := e.displacement(elapsed, height)
	return float32(stretch / (edgePullGain * (1 - math.Abs(stretch)/float64(height))))
}

// readerElasticScroll 将同一套回弹应用于编辑器和预览视口
func readerElasticScroll(
	read func() readerScrollMetrics,
	scrollTo func(float32),
	relayout func(),
) (s.Attr, func(ui.ScrollEvent) bool) {
	c := ui.Current()
	var edge readerEdge
	var wheel readerWheelGlide
	var pending bool
	var position float32
	shift := ui.NewSignal(float32(0))
	var shown float32
	// 位姿变化后显式重排，避免回弹动画只更新状态却漏掉绘制提交
	setShift := func(offset float32) {
		if offset == shown {
			return
		}
		shown = offset
		shift.Set(offset)
		if relayout != nil {
			relayout()
		}
	}
	loop := ui.OnFrame(func(f ui.Frame) bool {
		m := read()
		// ScrollState 在布局提交后才报告新位置，首帧沿用已请求的位置
		if pending {
			m.y = position
			pending = false
		}
		if wheel.active {
			if c.Preferences().ReduceMotion {
				next := wheel.finish(m.y)
				if next != m.y {
					scrollTo(next)
					m.y = next
					position, pending = next, true
				}
				wheel.settle(m.y, false)
			} else {
				next, active := wheel.step(f.Now, m.y)
				if next != m.y {
					scrolled, handled := edge.accept(ui.ScrollEvent{DY: next - m.y}, f.Now, m)
					if handled && scrolled != m.y {
						scrollTo(scrolled)
						m.y = scrolled
						position, pending = scrolled, true
					}
				}
				wheel.settle(m.y, active)
			}
		}
		setShift(edge.offset(f.Now, m, c.Preferences().ReduceMotion))
		active := edge.pull != 0 || wheel.active
		if !active {
			pending = false
		}
		return active
	})
	loop.Stop()

	return s.Pose(func() s.Transform { return s.Transform{Y: shift.Get()} }), func(ev ui.ScrollEvent) bool {
		m := read()
		if m.height <= 0 {
			return false
		}
		if pending {
			m.y = position
		}
		now := c.Now()
		reduceMotion := c.Preferences().ReduceMotion
		if ev.DY != 0 && ev.Mods&ui.Shift == 0 && !ev.Precise && !reduceMotion {
			wheel.add(now, m.y, ev.DY)
			loop.Start()
			return true
		}
		wheel.finish(m.y)
		next, handled := edge.accept(ev, now, m)
		if handled && next != m.y {
			scrollTo(next)
			m.y = next
			position, pending = next, true
		}
		setShift(edge.offset(now, m, c.Preferences().ReduceMotion))
		if edge.pull != 0 || wheel.active {
			loop.Start()
		} else {
			loop.Stop()
			pending = false
		}
		return handled
	}
}

func editorReaderScroll(ed *editor.State, height float32) readerScrollMetrics {
	minY, maxY := ed.ScrollRange()
	return readerScrollMetrics{
		y:      float32(ed.ScrollY()),
		minY:   float32(minY),
		maxY:   float32(maxY),
		height: height,
	}
}

// scrollEditorTo 更新编辑器滚动状态并同时重排编辑器和外层滚动容器
func scrollEditorTo(
	ed *editor.State,
	scroll *ui.Signal[float32],
	relayoutEditor func(),
	relayoutContainer func(),
	y float32,
) {
	ed.SetScrollY(float64(y))
	scroll.Set(y)
	relayoutEditor()
	relayoutContainer()
}
