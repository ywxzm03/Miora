package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/app"
)

const (
	// 与 Rill 阅读器使用相同的阻尼、停留时间和动量参数
	edgeHold           = 20 * time.Millisecond
	edgePullGain       = 0.55
	edgeRestDistance   = 0.5
	edgeSampleInterval = 4 * time.Millisecond
	edgeDecay          = 20.0 / 1.6
	edgeVelocityGain   = 0.31
	edgeVelocityWindow = 100 * time.Millisecond
)

type readerScrollMetrics struct {
	y, maxY, height float32
}

type readerEdge struct {
	pull         float32
	releaseAt    time.Time
	releaseSpeed float64
	lastScrollAt time.Time
	momentumHit  bool
}

// accept 保持逻辑滚动范围，只将越界的位移交给回弹动画
func (e *readerEdge) accept(ev ui.ScrollEvent, now time.Time, m readerScrollMetrics) (float32, bool) {
	if ev.DY == 0 || ev.Mods&ui.Shift != 0 || m.maxY <= 0 {
		return m.y, false
	}
	interval := now.Sub(e.lastScrollAt)
	e.lastScrollAt = now
	var held float32
	if !ev.Momentum && e.atEdge(m) {
		held = e.visiblePull(now, m.height)
	}
	next := m.y + ev.DY - held
	position := min(m.maxY, max(0, next))
	excess := position - next
	if excess == 0 {
		e.pull = 0
		e.momentumHit = false
		return position, held != 0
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
	return e.pull > 0 && m.y == 0 || e.pull < 0 && m.y == m.maxY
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
func readerElasticScroll(read func() readerScrollMetrics, scrollTo func(float32)) (s.Attr, func(ui.ScrollEvent) bool) {
	c := ui.Current()
	var edge readerEdge
	var pending bool
	var position float32
	shift := ui.NewSignal(float32(0))
	loop := ui.OnFrame(func(f ui.Frame) bool {
		m := read()
		// ScrollState 在布局提交后才报告新位置，首帧沿用已请求的位置
		if pending {
			m.y = position
			pending = false
		}
		shift.Set(edge.offset(f.Now, m, c.Preferences().ReduceMotion))
		return edge.pull != 0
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
		next, handled := edge.accept(ev, now, m)
		if handled && next != m.y {
			scrollTo(next)
			m.y = next
			position, pending = next, true
		}
		shift.Set(edge.offset(now, m, c.Preferences().ReduceMotion))
		if edge.pull != 0 {
			loop.Start()
		} else {
			loop.Stop()
			pending = false
		}
		return handled
	}
}

func editorReaderScroll(ed *editor.State, height float32) readerScrollMetrics {
	return readerScrollMetrics{
		y:      float32(ed.ScrollY()),
		maxY:   float32(max(0, ed.LineTop(ed.Buffer.LineCount())-ed.ViewportHeight())),
		height: height,
	}
}

func readerProgressRatio(y, maxY float32) float64 {
	if maxY <= 0 {
		return 0
	}
	return float64(min(1, max(0, y/maxY)))
}

type editReadingProgress struct {
	tabID string
	ratio float64
}

// readingProgressView 复用 Rill 工具栏底部的 1 DIP 底线和 2 DIP 进度线
func readingProgressView(a *app.App, vb *viewBridge) {
	ui.Show(func() bool { return a.ActiveTabID.Get() != "" }, func() {
		progress := func() float64 {
			id := a.ActiveTabID.Get()
			if a.ViewMode.Get() == app.ModePreview {
				if tab := a.TabByID(id); tab != nil {
					return readerProgressRatio(tab.PreviewScroll.Y(), tab.PreviewScroll.MaxY())
				}
			} else if sample := vb.editProgress.Get(); sample.tabID == id {
				return sample.ratio
			}
			return 0
		}
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(1), s.Width(s.Fill),
			s.Background(s.Hex("#E4E4E0")), s.ZIndex(1)).PassThrough(true)
		ui.Box().Role(ui.RoleProgress).Label("阅读进度").Range(0, 1, progress).PassThrough(true).
			Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Height(2), s.ZIndex(2),
				s.Width(func() s.Length { return s.Percent(float32(progress()) * 100) }),
				s.Background(s.Hex("#171717").Alpha(0.55)))
	})
}
