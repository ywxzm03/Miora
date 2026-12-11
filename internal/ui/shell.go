package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mdx/internal/app"
	"mdx/internal/media"
)

// viewBridge coordinates UI-only preview anchor jumps, shared media/math/mermaid renderers,
// and immersive-bar hover state without leaking UI types into app.
type viewBridge struct {
	mounts                 map[string]*previewMount
	images                 *media.Loader
	math                   *media.MathRenderer
	mermaid                *media.MermaidRenderer
	suppressImmersiveHover bool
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
	tabID, anchor, needsScroll := a.JumpOutline(ord)
	if !needsScroll {
		return
	}
	if m, ok := vb.mounts[tabID]; ok {
		m.view.ScrollToAnchor(anchor)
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
		ui.Shortcut(ui.Cmd, ui.KeyE, func() { a.ToggleViewMode() })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() { a.ToggleImmersiveMode() })
		ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() { a.ToggleSidebarOpen() })

		rightPane := func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.MinWidth(0),
				s.Background(lightPalette.EditorBg),
			).Children(func() {
				ui.Show(a.ImmersiveMode, func() {
					immersiveTopBarView(a, vb)
				}, func() {
					rightHeaderView(a, vb)
				})
				readerPaneView(a, vb)
			})
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(lightPalette.EditorBg),
		).Children(func() {
			ui.Show(func() bool { return isWelcomeState(a) }, func() {
				welcomeScreenView(a)
			}, func() {
				ui.Show(func() bool { return a.SidebarOpen.Get() && !a.ImmersiveMode.Get() }, func() {
					ui.Split(a.SidebarWidth, func() {
						sidebarView(a, vb)
					}, rightPane).
						Gap(0).
						Reset(260).
						Limits(ui.SplitLimits{
							FirstMin:  200,
							FirstMax:  420,
							SecondMin: 360,
						}).
						Style(s.Width(s.Fill), s.Height(s.Fill))
				}, rightPane)
			})
		})
	}
}
