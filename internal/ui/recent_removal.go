package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/l10n"
)

const recentRemoveDuration = 200 * time.Millisecond

var recentRemoveMotion = ui.Animation{Duration: recentRemoveDuration, Ease: ui.EaseInOut}

type recentRemovalState struct {
	app       *app.App
	dir       string
	removing  *ui.Signal[bool]
	row       ui.Element
	height    float32
	animation ui.Animation
}

func newRecentRemoval(a *app.App, dir string, animation ui.Animation) *recentRemovalState {
	return &recentRemovalState{
		app:       a,
		dir:       dir,
		removing:  ui.NewSignal(false),
		animation: animation,
	}
}

func (r *recentRemovalState) Render(content func(removing func() bool, remove func())) {
	c := ui.Current()
	progress := ui.NewAnimated(0, r.animation)
	start := func() { progress.Set(1) }
	r.row = ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		p := progress.Get()
		if r.removing.Get() && p > 0 {
			return s.Height(r.height * (1 - p))
		}
		return s.Attr{}
	})).Children(func() {
		// Fade and close the row together so no blank colored strip remains.
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true), s.Dynamic(func() s.Attr {
			p := progress.Get()
			return s.Of(
				s.Opacity(1-p),
				s.Translate(6*p, 0),
			)
		})).Children(func() {
			content(r.removing.Get, func() {
				if r.removing.Peek() {
					return
				}
				r.height = r.row.Bounds().H
				r.removing.Set(true)
				start()
				c.After(r.animation.Duration, func() { r.app.RemoveRecentDir(r.dir) })
			})
		})
	})
}

func recentRemoveButton(dir string, removing func() bool, color func() s.Color, onRemove func()) {
	hovered := ui.NewSignal(false)
	ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true)).OnHover(func(in bool) {
		hovered.Set(in)
	}).Children(func() {
		ui.Show(func() bool { return hovered.Get() && !removing() }, func() {
			ui.Box().Role(ui.RoleButton).Label(l10n.F("从最近打开移除 %s", dir)).Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(6), s.Cursor(s.CursorPointer), s.Background(s.RGBA(127, 127, 127, 0.16)),
			).OnClick(onRemove).Children(func() {
				ui.Icon(iconClose).Style(s.Width(12), s.Height(12), s.TextColor(color))
			})
		})
	})
}
