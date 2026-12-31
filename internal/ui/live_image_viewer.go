package ui

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
)

type liveImagePose struct {
	scale float32
	pan   ui.Point
}

func liveImageViewer(title string, src ui.ImageSource) {
	const fitFraction = 0.88
	c := ui.Current()
	naturalW, naturalH := imageNaturalSize(src)
	pose := ui.NewSignal(liveImagePose{scale: 1})
	hudVisible := ui.NewSignal(false)
	hudHovered := ui.NewSignal(false)
	var hideHUD func()
	ui.OnCleanup(func() {
		if hideHUD != nil {
			hideHUD()
		}
	})
	revealHUD := func() {
		hudVisible.Set(true)
		if hideHUD != nil {
			hideHUD()
		}
		hideHUD = c.After(1800*time.Millisecond, func() {
			if !hudHovered.Peek() {
				hudVisible.Set(false)
			}
		})
	}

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
	resetZoom := func() {
		pose.Set(liveImagePose{scale: 1})
	}
	zoomCenter := func(factor float32) {
		view := size.Get()
		zoomAt(view.Width/2, view.Height/2, factor)
	}

	var dragging bool
	var last ui.Point
	viewport.OnPinch(func(ev ui.Pinch) {
		revealHUD()
		zoomAt(ev.X, ev.Y, ev.Scale)
	}).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		revealHUD()
		if !ev.Momentum {
			delta := min(120, max(-120, ev.DY))
			zoomAt(ev.X, ev.Y, float32(math.Exp(-float64(delta)/240)))
		}
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerMove {
			revealHUD()
		}
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			revealHUD()
			if ev.Clicks == 2 {
				if math.Abs(float64(pose.Peek().scale-1)) > 0.05 {
					resetZoom()
				} else {
					zoomAt(ev.X, ev.Y, 2)
				}
				dragging = false
				return
			}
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

		ui.Show(func() bool { return hudVisible.Get() || hudHovered.Get() }, func() {
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Right(0),
				s.Bottom(22),
				s.Justify(s.Center),
				s.ZIndex(2),
				hoverRevealMotion,
			).IgnoreInput(false).Children(func() {
				ui.Row().OnHover(hudHovered.Set).Style(
					s.Padding(4, 6),
					s.Gap(2),
					s.Align(s.Center),
					s.Radius(appPalette.PillRadius),
					s.Background(appPalette.SurfaceElevated),
					s.BorderWidth(1),
					s.BorderStyle(s.Solid),
					s.BorderColor(appPalette.PopoverBorder),
					popoverElevation(),
				).Children(func() {
					viewerHUDIconButton(l10n.T("缩小"), icons.Minus, func() { zoomCenter(0.8) })
					ui.Box().Role(ui.RoleButton).Label(l10n.T("重置缩放")).Style(
						s.Height(26), s.MinWidth(52), s.Padding(0, 8), s.Radius(appPalette.PillRadius),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
						s.TextColor(appPalette.TextPrimary),
						s.Hover(s.Background(appPalette.HoverBg)),
						s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.96)),
					).OnClick(resetZoom).Children(func() {
						ui.Text(func() string {
							return fmt.Sprintf("%d%%", int(math.Round(float64(pose.Get().scale)*100)))
						}).Unselectable().Style(s.FontSize(12), s.FontWeight(s.Weight(500)), s.NoWrap(true))
					})
					viewerHUDIconButton(l10n.T("放大"), icons.Plus, func() { zoomCenter(1.25) })
					ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 4), s.Background(appPalette.PopoverSeparator))
					viewerHUDIconButton(l10n.T("复制图片"), icons.Copy, func() { copyLiveImage(c, src) })
				})
			})
		})
	})
}

func viewerHUDIconButton(label string, icon *ui.SVG, onClick func()) {
	ui.Box().Role(ui.RoleButton).Label(label).Tooltip(label).Style(
		s.Width(26), s.Height(26), s.Radius(appPalette.PillRadius),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.TextColor(appPalette.TextSecondary),
		s.Hover(s.Background(appPalette.HoverBg), s.TextColor(appPalette.TextPrimary)),
		s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.94)),
	).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
	})
}
