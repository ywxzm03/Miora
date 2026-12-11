package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
)

// viewBridge coordinates UI-only preview anchor jumps between Outline and Reader without leaking UI types into app.
type viewBridge struct {
	mounts                 map[string]*PreviewMount
	suppressImmersiveHover bool
}

func newViewBridge() *viewBridge {
	return &viewBridge{mounts: make(map[string]*PreviewMount)}
}

func (vb *viewBridge) jumpOutline(a *app.App, ord int) {
	tab := a.ActiveTab()
	if tab == nil {
		return
	}
	items := tab.Outline.Peek().Items
	if ord < 0 || ord >= len(items) {
		return
	}
	tab.ActiveHeading.Set(ord)

	if a.ViewMode.Peek() == app.ModeEdit {
		line := items[ord].SourceLine - 1
		if line < 0 {
			line = 0
		}
		tab.Editor.GoTo(editor.Pos{Line: line, Col: 0})
		return
	}
	if m, ok := vb.mounts[tab.ID]; ok && m.View != nil {
		m.View.ScrollToAnchor(mdxmd.OutlineAnchor(ord))
	}
}

// NewView returns the root native UI view function for mygo.WindowOptions.Content.
func NewView(a *app.App) func() {
	return func() {
		c := ui.Current()
		a.SetPost(c.Post)

		vb := newViewBridge()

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

		// Cross-platform shortcuts (ui.Cmd maps to Command on macOS and Ctrl on Windows).
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { a.SaveActiveTab() })
		ui.Shortcut(ui.Cmd, ui.KeyO, func() {
			if a.SupportsUnifiedOpen() {
				a.OpenAnyDialog()
			} else {
				a.OpenFilesDialog()
			}
		})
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
