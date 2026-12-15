package ui

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type liveImagePose struct {
	scale float32
	pan   ui.Point
}

func liveImageViewer(title string, src ui.ImageSource) {
	const fitFraction = 0.88
	naturalW, naturalH := imageNaturalSize(src)
	pose := ui.NewSignal(liveImagePose{scale: 1})
	viewport := ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Background(appPalette.EditorBg),
	)
	size := viewport.Size()
	bounds := func(view ui.Size, state liveImagePose) ui.Rect {
		width, height := max(1, view.Width*fitFraction), max(1, view.Height*fitFraction)
		if naturalW > 0 && naturalH > 0 {
			fit := min(width/naturalW, height/naturalH)
			width, height = naturalW*fit, naturalH*fit
		}
		width, height = width*state.scale, height*state.scale
		panX, panY := max(0, (width-view.Width)/2), max(0, (height-view.Height)/2)
		return ui.Rect{
			X: (view.Width-width)/2 + min(panX, max(-panX, state.pan.X)),
			Y: (view.Height-height)/2 + min(panY, max(-panY, state.pan.Y)),
			W: width, H: height,
		}
	}
	setPose := func(view ui.Size, state liveImagePose) {
		center := bounds(view, state).Center()
		state.pan = ui.Point{X: center.X - view.Width/2, Y: center.Y - view.Height/2}
		pose.Set(state)
	}
	zoomAt := func(x, y, factor float32) {
		view, state := size.Get(), pose.Peek()
		next := min(8, max(0.2, state.scale*factor))
		if next == state.scale {
			return
		}
		ratio := next / state.scale
		center := bounds(view, state).Center()
		setPose(view, liveImagePose{scale: next, pan: ui.Point{
			X: x + (center.X-x)*ratio - view.Width/2,
			Y: y + (center.Y-y)*ratio - view.Height/2,
		}})
	}
	var dragging bool
	var last ui.Point
	viewport.OnPinch(func(ev ui.Pinch) {
		zoomAt(ev.X, ev.Y, ev.Scale)
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		if !ev.Momentum {
			delta := min(120, max(-120, ev.DY))
			zoomAt(ev.X, ev.Y, float32(math.Exp(-float64(delta)/240)))
		}
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			dragging, last = true, ev.Window
		case ui.PointerMove:
			if dragging {
				view, state := size.Get(), pose.Peek()
				center := bounds(view, state).Center()
				state.pan.X = center.X - view.Width/2 + ev.Window.X - last.X
				state.pan.Y = center.Y - view.Height/2 + ev.Window.Y - last.Y
				setPose(view, state)
				last = ev.Window
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	}).Children(func() {
		rect := func() ui.Rect { return bounds(size.Get(), pose.Get()) }
		ui.Image(func() ui.ImageSource { return src }).Fit(ui.Contain).Label(title).Style(
			s.Position(s.Absolute),
			s.Left(func() float32 { return rect().X }),
			s.Top(func() float32 { return rect().Y }),
			s.Width(func() float32 { return rect().W }),
			s.Height(func() float32 { return rect().H }),
		)
	})
}
