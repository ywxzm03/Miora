package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
	"mdx/internal/media"
)

var (
	workspaceMotion     = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut}
	outlineScrollMotion = ui.Animation{Duration: 350 * time.Millisecond, Ease: ui.EaseOut}
)

// viewBridge coordinates preview anchor jumps, file tree focus, and shared document renderers.
type viewBridge struct {
	mounts      map[string]*previewMount
	editOutline func(line int)
	fileTree    ui.Element
	images      *media.Loader
	math        *media.MathRenderer
	mermaid     *media.MermaidRenderer
}

func newViewBridge(loader *media.Loader) *viewBridge {
	if loader == nil {
		loader = media.NewLoader(media.Options{})
	}
	return &viewBridge{
		mounts:  make(map[string]*previewMount),
		images:  loader,
		math:    media.NewMathRenderer(),
		mermaid: media.NewMermaidRenderer(),
	}
}

func (vb *viewBridge) jumpOutline(a *app.App, ord int) {
	tab, heading, ok := a.SelectOutlineHeading(ord)
	if !ok {
		return
	}
	if a.ViewMode.Peek() == app.ModeEdit {
		if vb.editOutline != nil {
			vb.editOutline(heading.SourceLine - 1)
		}
		return
	}
	if m, ok := vb.mounts[tab.ID]; ok {
		if sentinel := m.sentinels[ord]; sentinel != nil && sentinel.Valid() {
			sentinel.ScrollIntoView(ui.ScrollIntoViewOptions{
				Align:     s.Start,
				Animation: &outlineScrollMotion,
			})
			return
		}
		m.view.ScrollToAnchor(mdxmd.OutlineAnchor(ord))
	}
}

// NewView returns the root native UI view function for mygo.WindowOptions.Content.
func NewView(a *app.App) func() {
	return newViewWithMedia(a, nil)
}

func newViewWithMedia(a *app.App, loader *media.Loader) func() {
	return func() {
		c := ui.Current()
		a.SetPost(c.Post)

		vb := newViewBridge(loader)

		// Position transient status/mode toasts slightly higher than the default bottom margin (16 -> 28 DIP).
		ui.ToastViewport(func(v ui.Element) {
			v.Style(s.AlignSelf(s.Center), s.Margin(s.AutoMargin, 16, 28, 16))
		})

		// Display transient status/mode reminders via a single replaced toast slot.
		ui.Watch(a.StatusSeq.Get, func(seq, prev uint64) {
			if seq == 0 || seq == prev {
				return
			}
			msg := a.StatusMessage.Peek()
			if msg == "" {
				return
			}
			c.AddToast(ui.Toast{
				ID:      "mdx-status",
				Title:   msg,
				Timeout: 2200 * time.Millisecond,
			})
		})

		// Cross-platform shortcuts (ui.Cmd maps to Command on macOS and Ctrl on Windows/Linux).
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.SaveActiveTab() })
		ui.Shortcut(ui.Cmd, ui.KeyO, func() { a.OpenPrimaryDialog() })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, func() { a.OpenFolderDialog() })
		ui.Shortcut(ui.Cmd, ui.KeyW, func() {
			if id := a.ActiveTabID.Peek(); id != "" {
				a.RequestCloseTab(id)
			}
		})
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyLeft, func() { a.SelectAdjacentTab(-1) })
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyRight, func() { a.SelectAdjacentTab(1) })
		ui.Shortcut(ui.Cmd, ui.KeyE, func() { a.ToggleViewMode() })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() { a.ToggleImmersiveMode() })
		ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() { a.ToggleSidebarOpen() })

		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(lightPalette.EditorBg),
		).Children(func() {
			ui.Show(func() bool { return isWelcomeState(a) }, func() {
				welcomeScreenView(a)
			}, func() {
				workspaceView(a, vb)
			})
		})
	}
}

func workspaceView(a *app.App, vb *viewBridge) {
	open := func() bool { return a.SidebarOpen.Get() && !a.ImmersiveMode.Get() }
	reveal := ui.AnimateTo(func() float32 {
		if open() {
			return 1
		}
		return 0
	}, workspaceMotion)
	immersive := ui.AnimateTo(func() float32 {
		if a.ImmersiveMode.Get() {
			return 1
		}
		return 0
	}, workspaceMotion)

	window := ui.Current().Size()
	titleBar := ui.Current().TitleBar()
	pointer := ui.NewSignal(ui.Point{Y: -1})
	pointerInReader := ui.NewSignal(false)
	controlsHovered := func() bool {
		p := pointer.Get()
		return pointerInReader.Get() && p.Y >= 0 && p.Y < 100 && p.X >= window.Get().Width-titleBar.Get().Right-180
	}
	limits := ui.SplitLimits{FirstMin: 200, FirstMax: 420, SecondMin: 360}
	sidebarWidth := func() float32 {
		return max(limits.FirstMin, min(a.SidebarWidth.Get(), limits.FirstMax, window.Get().Width-limits.SecondMin))
	}
	visibleWidth := func() float32 { return sidebarWidth() * reveal.Get() }
	readerWidth := func() float32 { return max(0, window.Get().Width-visibleWidth()) }

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Width(visibleWidth), s.Height(s.Fill), s.NoShrink(true), s.Overflow(s.Clip)).Children(func() {
			ui.Show(func() bool { return open() || reveal.Get() > 0 }, func() {
				ui.Box().Disabled(func() bool { return !open() }).DimDisabled(false).
					Style(s.Position(s.Absolute), s.Right(0), s.Width(sidebarWidth), s.Height(s.Fill)).
					Children(func() { sidebarView(a, vb) })
			})
		})
		reader := ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0))
		reader.OnHover(pointerInReader.Set).OnPointerMove(func(x, y float32) {
			wx, wy := reader.LocalToWindow(x, y)
			pointer.Set(ui.Point{X: wx, Y: wy})
		}).Children(func() {
			rightHeaderView(a, reveal, visibleWidth, controlsHovered, immersive)
			ui.Show(a.ImmersiveMode.Get, func() {
				immersiveDragRegion(pointerInReader, pointer)
			})
			readerPaneView(a, vb, readerWidth, immersive)
			immersiveExitControl(a, controlsHovered)
		})

		// The native divider handles resizing when open. Keeping both panes outside
		// the split lets the sidebar reach zero without remounting the reader.
		ui.Show(func() bool { return open() && reveal.Settled() }, func() {
			ui.Split(a.SidebarWidth, func() {}, func() {}).
				Gap(0).
				Reset(260).
				Limits(limits).
				Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill),
					s.Dynamic(func() s.Attr {
						// The overlay needs only the grip; its empty panes would intercept wheel events.
						const gripHalfWidth = 4
						width := sidebarWidth()
						return s.ClipInset(s.Inset{
							Left:  width - gripHalfWidth,
							Right: window.Get().Width - width - gripHalfWidth,
						})
					}))
		})
	})
}
