package ui

import (
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/media"
	"github.com/ywxzm03/Miora/internal/settings"
)

var (
	workspaceMotion     = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut}
	outlineScrollMotion = ui.Animation{Duration: 350 * time.Millisecond, Ease: ui.EaseOut}
	hoverRevealMotion   = s.Of(
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}),
		s.Enter(s.Opacity(0)),
	)
	settingsBackdropMotion = s.Of(
		ui.Animate(&ui.Transition{
			Opacity:   true,
			Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
		}),
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
	)
)

// DefaultWindowWidth is also the reference width for document layout.
const DefaultWindowWidth = 1160

const modeChangeToast = "mode-change"

func renderWorkspaceToast(t ui.ToastParts) {
	background, foreground := s.Palette.Inverse, s.Palette.InverseText
	border := s.LightDark(s.RGBA(255, 255, 255, 0.10), s.RGBA(0, 0, 0, 0.14))
	if t.Type == modeChangeToast || t.Title == l10n.T("已保存") {
		background = ld("#FFFFFF", "#2E2E2E")
		foreground = ld("#1D1D1F", "#FAFAFA")
		border = appPalette.PopoverBorder
	}
	t.Root.Style(
		s.Padding(7, 16), s.Radius(appPalette.PillRadius), s.MaxWidth(480),
		s.Background(background), s.TextColor(foreground),
		s.BorderWidth(1), s.BorderStyle(s.Solid), s.BorderColor(border),
		popoverElevation(),
	)
	ui.Text(t.Title).Style(s.FontSize(13), s.FontWeight(s.Weight(500)))
}

// viewBridge coordinates reader and sidebar actions and shared document renderers.
type viewBridge struct {
	editOutline    func(line int)
	editOutlineGen uint64
	openFileMenu   func()
	fileTreeDialog func() bool
	fileTree       ui.Element
	fileTreeGen    uint64
	editorDetaches map[*editor.State]func()
	images         *media.Loader
	math           *media.MathRenderer
	mermaid        *media.MermaidRenderer
}

func newViewBridge(loader *media.Loader) *viewBridge {
	if loader == nil {
		loader = media.NewLoader(media.Options{})
	}
	return &viewBridge{
		editorDetaches: make(map[*editor.State]func()),
		images:         loader,
		math:           media.NewMathRenderer(),
		mermaid:        media.NewMermaidRenderer(),
	}
}

func (vb *viewBridge) setEditOutline(fn func(int)) uint64 {
	vb.editOutlineGen++
	vb.editOutline = fn
	return vb.editOutlineGen
}

func (vb *viewBridge) clearEditOutline(gen uint64) {
	if vb.editOutlineGen == gen {
		vb.editOutline = nil
	}
}

func (vb *viewBridge) bindFileTree(el ui.Element, openMenu func(), dialogOpen func() bool) uint64 {
	vb.fileTreeGen++
	vb.fileTree = el
	vb.openFileMenu = openMenu
	vb.fileTreeDialog = dialogOpen
	return vb.fileTreeGen
}

func (vb *viewBridge) clearFileTree(gen uint64) {
	if vb.fileTreeGen == gen {
		vb.fileTree = ui.Element{}
		vb.openFileMenu = nil
		vb.fileTreeDialog = nil
	}
}

func (vb *viewBridge) modalDialogOpen() bool {
	return vb.fileTreeDialog != nil && vb.fileTreeDialog()
}

// detachEditor detaches any active reader mount on ed before a DynamicOn remount attaches a new one.
func (vb *viewBridge) detachEditor(ed *editor.State) {
	if detach := vb.editorDetaches[ed]; detach != nil {
		detach()
	}
}

func (vb *viewBridge) trackEditorDetach(ed *editor.State, fn func()) func() {
	if vb.editorDetaches == nil {
		vb.editorDetaches = make(map[*editor.State]func())
	}
	detached := false
	detach := func() {
		if detached {
			return
		}
		detached = true
		delete(vb.editorDetaches, ed)
		fn()
	}
	vb.editorDetaches[ed] = detach
	return detach
}

func (vb *viewBridge) clearCaches() {
	if vb.images != nil {
		vb.images.Clear()
	}
	if vb.math != nil {
		vb.math.Release()
	}
	if vb.mermaid != nil {
		vb.mermaid.Clear()
	}
}

func (vb *viewBridge) releaseIdleCaches() {
	vb.clearCaches()
	go func() {
		runtime.GC()
		debug.FreeOSMemory()
	}()
}

func (vb *viewBridge) jumpOutline(a *app.App, ord int) {
	_, heading, ok := a.SelectOutlineHeading(ord)
	if !ok {
		return
	}
	if vb.editOutline != nil {
		vb.editOutline(heading.SourceLine - 1)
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
		rootTransparent := windowRootTransparent(c, a, true)
		bindWindowTheme(c, a, rootTransparent)

		vb := newViewBridge(loader)
		var cancelIdleFree func()
		cancelDelayedFree := func() {
			if cancelIdleFree != nil {
				cancelIdleFree()
				cancelIdleFree = nil
			}
		}
		ui.OnCleanup(func() {
			cancelDelayedFree()
			vb.clearCaches()
		})
		ui.Watch(func() int { return len(a.Tabs.Get()) }, func(count, prev int) {
			if count > 0 {
				cancelDelayedFree()
				return
			}
			if prev > 0 {
				vb.releaseIdleCaches()
				cancelDelayedFree()
				// 等待 DynamicOn 卸载末标签视图与帧缓冲后再归还空闲页给操作系统
				cancelIdleFree = c.After(450*time.Millisecond, func() {
					cancelIdleFree = nil
					if len(a.Tabs.Peek()) == 0 {
						vb.releaseIdleCaches()
					}
				})
			}
		})

		ui.ToastViewportBase(func(v ui.Element) {
			v.Style(s.Gap(8), s.Align(s.Center), s.AlignSelf(s.Center), s.Margin(s.AutoMargin, 16, 28, 16))
		}, renderWorkspaceToast)

		ui.Watch(a.StatusSeq.Get, func(seq, prev uint64) {
			if seq == 0 || seq == prev {
				return
			}
			msg := a.StatusMessage.Peek()
			if msg == "" {
				return
			}
			toast := ui.Toast{
				ID:      "miora-status",
				Title:   msg,
				Timeout: 2200 * time.Millisecond,
			}
			if a.StatusModeChange.Peek() {
				toast.Type = modeChangeToast
			}
			c.AddToast(toast)
		})

		// Cross-platform shortcuts (ui.Cmd maps to Command on macOS and Ctrl on Windows/Linux).
		whenInteractive := func(fn func()) func() {
			return func() {
				if a.SettingsOpen.Peek() || a.UnsavedPrompt.Peek() != nil {
					return
				}
				fn()
			}
		}
		ui.Shortcut(ui.Cmd, ui.KeyS, whenInteractive(func() { a.SaveActiveTab() }))
		ui.Shortcut(ui.Cmd, ui.KeyO, whenInteractive(func() { a.OpenFilesDialog() }))
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, whenInteractive(func() { a.OpenFolderDialog() }))
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyC, whenInteractive(func() {
			if vb.fileTree.FocusWithin() && !c.FocusTakesText() {
				if target, ok := selectedFileTreeTarget(a, a.FileTreeSelected.Peek()); ok {
					c.WriteClipboard(target.Path)
					return
				}
			}
			if tab := a.ActiveTab(); tab != nil && tab.Path != "" {
				c.WriteClipboard(tab.Path)
			}
		}))
		ui.Shortcut(ui.Cmd, ui.KeyW, whenInteractive(func() {
			if id := a.ActiveTabID.Peek(); id != "" {
				a.RequestCloseTab(id)
			}
		}))
		ui.Shortcut(ui.Cmd, ui.KeyF, whenInteractive(func() {
			if tab := a.ActiveTab(); tab != nil && tab.Editor != nil {
				tab.Editor.OpenFind(false)
			}
		}))
		ui.Shortcut(ui.Cmd, ui.KeyR, whenInteractive(func() {
			if tab := a.ActiveTab(); tab != nil && tab.Editor != nil && tab.Editor.FindOpen() {
				tab.Editor.ToggleFindReplace()
			}
		}))
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeySemicolon, whenInteractive(func() {
			if tab := a.ActiveTab(); tab != nil && tab.Editor != nil && tab.Editor.FindReplacing() {
				tab.Editor.ReplaceOne()
			}
		}))
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyQuote, whenInteractive(func() {
			if tab := a.ActiveTab(); tab != nil && tab.Editor != nil && tab.Editor.FindReplacing() {
				tab.Editor.ReplaceAll()
			}
		}))
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyLeft, whenInteractive(func() { a.SelectAdjacentTab(-1) }))
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyRight, whenInteractive(func() { a.SelectAdjacentTab(1) }))
		ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
			if a.UnsavedPrompt.Peek() != nil {
				return
			}
			a.OpenSettings(settings.SectionGeneral)
		})

		ui.Dynamic(func() {
			st := a.Settings.Get()
			for _, id := range []settings.ActionID{
				settings.ActionImmersiveMode,
				settings.ActionTypewriterMode,
				settings.ActionToggleReaderFold,
			} {
				actionID := id
				if mods, key, ok := parseShortcut(st.Shortcut(actionID)); ok {
					ui.Shortcut(mods, key, whenInteractive(func() { runViewAction(a, actionID) }))
				}
			}
		})

		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(func() s.Color {
				if rootTransparent() {
					return s.Transparent
				}
				return appPalette.EditorBg
			}),
		).Children(func() {
			ui.DynamicOn(a.Lang.Get, func(_ l10n.Lang) {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					workspaceView(a, vb)
				})
			})
			mountUnsavedPromptDialog(a)

			ui.Show(a.SettingsOpen, func() {
				ui.Overlay(func() {
					ui.Box().Label(func() string {
						return l10n.TFor(a.Lang.Get(), "设置窗口遮罩")
					}).Modal().Style(
						s.Position(s.Absolute),
						s.Insets(0),
						s.Background(appPalette.BackdropOverlay),
						settingsBackdropMotion,
					)
				})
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
		reader := ui.Column().Style(
			s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Background(appPalette.EditorBg),
			s.Dynamic(func() s.Attr {
				if reveal.Get() > 0 {
					return s.Of(s.BorderWidth(0, 0, 0, 1), s.BorderStyle(s.Solid), s.BorderColor(appPalette.SidebarDivider))
				}
				return s.Attr{}
			}),
		)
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

		// 分栏只提供拖拽手柄；两侧面板留在外层，侧栏收窄时不会重挂载阅读区
		ui.Show(func() bool { return open() && reveal.Settled() }, func() {
			ui.Split(a.SidebarWidth, func() {}, func() {}).
				Gap(0).
				Reset(260).
				Limits(limits).
				Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill),
					s.Dynamic(func() s.Attr {
						// 仅保留手柄区域，避免空面板拦截滚轮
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
