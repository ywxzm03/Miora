package ui

import (
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"mdx/internal/markdownview"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
	"mdx/internal/media"
)

// previewRenderCtx 在顶层视图、列表和 details 内容之间共享预览渲染依赖。
type previewRenderCtx struct {
	th                      *markdown.Theme
	images                  *media.Loader
	math                    *media.MathRenderer
	mermaid                 *media.MermaidRenderer
	baseDir                 string
	refDefs                 string
	refSource               string
	sourcePrepared          bool
	ownsSource              bool
	doc                     *parser.Document
	docSource               string
	lineIndex               *mdxmd.SourceIndex
	headingOrdinals         []int
	onLink                  func(dest string)
	onFootnote              func(label string)
	footnoteNumber          func(label string) int
	onChangeLang            func(sourceLine int, newLang string) bool
	onMediaLoad             func()
	registerHeadingSentinel func(ord int)
	anchorBlock             func(d *parser.Document, name string) int
}

// previewMount 保存单个标签在预览模式下的独立渲染上下文。
type previewMount struct {
	view          *markdown.ViewElement
	sentinels     map[int]*ui.Element
	sentinelOrds  []int
	scrollEl      ui.Element
	virtual       bool
	jumping       bool
	jumpCancel    func()
	pinnedHeading int
	pinnedSeen    bool
}

const (
	readerTopPadding               float32 = 16
	readerImmersiveTopPaddingRatio float32 = 0.08
	readerTopFadeOverlap           float32 = 32
	editorHorizontalPadding        float32 = 28
	previewHorizontalPadding       float32 = 36
	readerNormalTextMaxWidth       float32 = 820
	readerImmersiveTextMaxWidth    float32 = 900
	previewVirtualizeAfterBytes            = 128 << 10
	previewVirtualizeAfterBlocks           = 400
	previewVirtualizeListItems             = 200
	previewMaxOuterListRows                = 4096
)

type previewLayout uint8

const (
	previewPlain previewLayout = iota
	previewDense
	previewLarge
)

func readerImmersiveTopPaddingForHeight(windowHeight float32) float32 {
	return windowHeight * readerImmersiveTopPaddingRatio
}

func readerTopPaddingFor(immersive, windowHeight float32) float32 {
	immersiveTop := readerImmersiveTopPaddingForHeight(windowHeight)
	return readerTopPadding + (immersiveTop-readerTopPadding)*immersive
}

func readerTopFadeHeightFor(immersive, windowHeight float32) float32 {
	return readerTopPaddingFor(immersive, windowHeight) + readerTopFadeOverlap
}

func readerTopFadeOpacity(immersive, windowHeight, scrollY float32) float32 {
	return immersive * readerEdgeFadeOpacity(scrollY, readerTopPaddingFor(immersive, windowHeight), readerTopFadeHeightFor(immersive, windowHeight))
}

func readerEdgeFadeOpacity(distance, padding, fadeHeight float32) float32 {
	return min(1, max(0, distance-padding)/fadeHeight)
}

func readerTextMaxWidth(readerWidth, immersive, horizontalPadding float32) float32 {
	capWidth := readerNormalTextMaxWidth +
		(readerImmersiveTextMaxWidth-readerNormalTextMaxWidth)*immersive
	return min(max(0, readerWidth-2*horizontalPadding), capWidth)
}

func readerPaneView(a *app.App, vb *viewBridge, readerWidth func() float32, immersive *ui.Animated) {
	ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(a.ActiveTabID.Get, func(tabID string) {
			tab := a.TabByID(tabID)
			if tab == nil {
				workspaceEmptyView()
				return
			}

			// 监听编辑器版本，同步脏状态、大纲与光标标题
			ui.Watch(tab.Editor.Version, func(_, _ uint64) {
				a.SyncTabText(tab)
			})

			editScroll := ui.NewSignal(float32(tab.Editor.ScrollY()))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				conflictBannerView(a, tab)
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).DrawOver(func(p *ui.Painter, r ui.Rect) {
					if a.ViewMode.Peek() == app.ModePreview {
						drawReaderBottomEdge(p, r, tab.PreviewScroll.MaxY()-tab.PreviewScroll.Y())
						return
					}
					m := editorReaderScroll(tab.Editor, r.H)
					drawReaderBottomEdge(p, r, m.maxY-m.y)
				}).Children(func() {
					ui.Show(func() bool { return a.ViewMode.Get() == app.ModePreview }, func() {
						previewTabView(a, tab, vb, readerWidth, immersive)
					}, func() {
						editTabView(a, tab, vb, readerWidth, immersive, editScroll)
					})
					readerTopEdgeFade(immersive, func() float32 {
						if a.ViewMode.Get() == app.ModePreview {
							return tab.PreviewScroll.Y()
						}
						return editScroll.Get()
					})
				})
			})
		})
	})
}

// readerTopEdgeFade 在正文离开文档顶部后，将靠近窗口顶部的文字渐隐到背景
func readerTopEdgeFade(immersive *ui.Animated, scrollY func() float32) {
	c := ui.Current()
	fadeHeight := func() float32 {
		return readerTopFadeHeightFor(immersive.Get(), c.Size().Get().Height)
	}
	opacity := func() float32 {
		return readerTopFadeOpacity(immersive.Get(), c.Size().Get().Height, scrollY())
	}
	ui.Show(func() bool {
		return opacity() > 0 && !c.Preferences().ReduceTransparency
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(fadeHeight),
			s.ZIndex(1),
			s.Opacity(opacity),
			ui.GradientFill(ui.LinearGradient{
				From: lightPalette.EditorBg, To: lightPalette.EditorBg.Alpha(0), Angle: 180,
			}),
		).IgnoreInput(true)
	})
}

const (
	readerBottomFadeHeight = 56
	readerBottomPadding    = readerBottomFadeHeight
)

// drawReaderBottomEdge 越接近文末，底部渐隐越弱
func drawReaderBottomEdge(p *ui.Painter, r ui.Rect, remaining float32) {
	opacity := readerEdgeFadeOpacity(remaining, readerBottomPadding, readerBottomFadeHeight)
	if opacity <= 0 || p.Preferences().ReduceTransparency {
		return
	}
	height := min(r.H, readerBottomFadeHeight)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - height, W: r.W, H: height}, ui.LinearGradient{
		From: lightPalette.EditorBg.Alpha(0), To: lightPalette.EditorBg.Alpha(opacity), Angle: 180,
	}, 0)
}

func conflictBannerView(a *app.App, tab *app.Tab) {
	ui.Show(func() bool { return tab.Conflict.Get() != app.ConflictNone }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 20),
			s.Gap(10),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Background(lightPalette.ConflictBg),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(lightPalette.ConflictBorder),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(func() string {
				if tab.Conflict.Get() == app.ConflictDeleted {
					return "原文件已在磁盘被删除，保存将按原路径重新创建"
				}
				return "磁盘文件已被其他程序修改，当前内存保留你的未保存更改"
			}).Style(s.FontSize(12.5), s.TextColor(lightPalette.TextPrimary))

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool { return tab.Conflict.Get() == app.ConflictChanged }, func() {
					bannerButton("从磁盘重载", func() { a.ReloadTab(tab) })
				})
				bannerButton("覆盖保存", func() { a.ForceSaveTab(tab) })
			})
		})
	})
}

func bannerButton(label string, onClick func()) {
	ui.Box().Label(label).Role(ui.RoleButton).Style(
		s.Padding(4, 10),
		s.Radius(6),
		s.Background(lightPalette.EditorBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(lightPalette.BorderSubtle),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(lightPalette.HoverBg)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(lightPalette.TextPrimary))
	})
}

// editorBindings 解绑编辑器内的 Cmd/Ctrl+Shift+Enter，让沉浸模式快捷键冒泡。
var editorBindings = []editor.Binding{
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyEnter, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyY, Command: editor.Redo},
}

var editorCursorMotion = &ui.Animation{
	Duration: 160 * time.Millisecond,
	Ease:     ui.EaseOut,
}

func configureEditor(ed *editor.State, baseTheme *ui.Theme) {
	ed.SoftWrap = true
	ed.LineNumbers = editor.LineNumbersOff
	ed.NoFolding = true
	ed.NoIndentGuides = true
	ed.NoActiveLine = true
	ed.NoAutoClose = true
	ed.NoScrollPastEnd = true
	ed.NoScrollbars = true
	ed.Theme = editorTheme(baseTheme)
	ed.Font = editor.Font{Size: 16.5}
	ed.LineHeight = 1.65
	ed.Bindings = editorBindings
	ed.CursorMotion = editorCursorMotion
}

// editorInputMayMoveViewport 覆盖会改变编辑器滚动位置或触发自动显露光标的输入
func editorInputMayMoveViewport(kind editor.InputKind) bool {
	switch kind {
	case editor.InputKeyDown,
		editor.InputText,
		editor.InputCommand,
		editor.InputPointerDown,
		editor.InputScroll:
		return true
	}
	return false
}

func editTabView(
	a *app.App,
	tab *app.Tab,
	vb *viewBridge,
	readerWidth func() float32,
	immersive *ui.Animated,
	editScroll *ui.Signal[float32],
) {
	c := ui.Current()
	configureEditor(tab.Editor, ui.Untrack(c.Theme))
	tab.Editor.Typewriter = a.TypewriterMode.Peek() && a.ViewMode.Peek() == app.ModeLive && a.ImmersiveMode.Peek()
	baseOnScroll := tab.Editor.OnScroll
	tab.Editor.OnScroll = func(y float64) {
		editScroll.Set(float32(y))
	}

	outlineMotion := ui.NewAnimated(1, outlineScrollMotion)
	var scrollOutline func(progress float32)
	stopOutlineScroll := func() {
		if scrollOutline != nil {
			scrollOutline = nil
			outlineMotion.Stop()
		}
	}

	var urlCtrl *markdownURLController
	var live *liveReader
	if isMarkdownEditor(tab.Editor) {
		urlCtrl = newMarkdownURLController(tab.Editor, c.OpenURL)
		urlCtrl.attach()
		tab.Editor.LinkRange = urlCtrl.linkRange
		live = newLiveReader(tab, vb, c.OpenURL, func(line int, language string) bool {
			return a.SetCodeBlockLanguage(tab, line, language)
		})
	}
	baseInput := tab.Editor.OnInput
	baseComposition := tab.Editor.CompositionRange
	if live != nil {
		tab.Editor.CompositionRange = func(start, end int) (int, int) {
			if a.ViewMode.Peek() == app.ModeLive {
				start, end = live.tableCompositionRange(start, end)
			}
			if baseComposition != nil {
				return baseComposition(start, end)
			}
			return start, end
		}
	}
	tab.Editor.OnInput = func(ev editor.InputEvent) bool {
		movesViewport := editorInputMayMoveViewport(ev.Kind)
		if movesViewport {
			stopOutlineScroll()
		}
		handled := live != nil && a.ViewMode.Peek() == app.ModeLive && live.input(ev)
		if !handled && urlCtrl != nil {
			handled = urlCtrl.handleInput(ev)
		}
		if !handled && baseInput != nil {
			handled = baseInput(ev)
		}
		if movesViewport {
			c.Post(func() {
				editScroll.Set(float32(tab.Editor.ScrollY()))
			})
		}
		return handled
	}
	ui.OnCleanup(func() {
		tab.Editor.OnInput = baseInput
		tab.Editor.CompositionRange = baseComposition
		tab.Editor.OnScroll = baseOnScroll
		tab.Editor.Typewriter = false
		if urlCtrl != nil {
			tab.Editor.LinkRange = nil
			urlCtrl.detach()
		}
	})

	var edEl ui.Element
	var onScroll func(ui.ScrollEvent) bool
	viewport := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Background(lightPalette.EditorBg),
		s.Overflow(s.Clip),
	)
	read := func() readerScrollMetrics {
		return editorReaderScroll(tab.Editor, viewport.LayoutBounds().H)
	}
	scrollTo := func(y float32) {
		scrollEditorTo(tab.Editor, editScroll, edEl.Relayout, viewport.Relayout, y)
	}
	var relayoutEdge func()
	var pose s.Attr
	pose, onScroll = readerElasticScroll(read, scrollTo, func() {
		if relayoutEdge != nil {
			relayoutEdge()
		}
	})
	viewport.OnScroll(func(ev ui.ScrollEvent) bool {
		if live != nil {
			live.finishTableMotion()
		}
		if ev.DY != 0 && ev.Mods&ui.Shift == 0 {
			stopOutlineScroll()
		}
		if onScroll(ev) {
			return true
		}
		if ev.DY == 0 || ev.Mods&ui.Shift != 0 {
			return false
		}
		x, y := viewport.LocalToWindow(ev.X, ev.Y)
		r := edEl.Bounds()
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return false
		}
		// 在正文两侧的留白上滚动时也移动编辑器
		m := read()
		next := min(m.maxY, max(m.minY, m.y+ev.DY))
		if next == m.y {
			return false
		}
		scrollTo(next)
		return true
	}).Children(func() {
		wrap := ui.Box().Style(
			s.Width(s.Fill),
			s.MaxWidth(func() float32 {
				return min(
					readerWidth(),
					readerTextMaxWidth(readerWidth(), immersive.Get(), editorHorizontalPadding)+
						2*editorHorizontalPadding,
				)
			}),
			s.Height(s.Fill),
			s.Padding(readerTopPadding, editorHorizontalPadding, 0, editorHorizontalPadding),
			s.PaddingTop(func() float32 {
				return readerTopPaddingFor(immersive.Get(), c.Size().Get().Height)
			}),
			pose,
		)
		relayoutEdge = wrap.Relayout
		if urlCtrl != nil {
			wrap.OnHover(func(in bool) {
				if !in {
					urlCtrl.leave()
				}
			})
		}
		wrap.Children(func() {
			edEl = editor.View(tab.Editor).
				Style(s.Width(s.Fill), s.Height(s.Fill)).
				OnShortcut(ui.Cmd, ui.KeyN, func() {
					if vb.openFileMenu != nil {
						vb.openFileMenu()
					}
				}).
				OnScroll(func(ev ui.ScrollEvent) bool {
					if ev.DY != 0 && ev.Mods&ui.Shift == 0 {
						stopOutlineScroll()
						if urlCtrl != nil {
							urlCtrl.leave()
						}
					}
					return onScroll(ev)
				})
			ui.Watch(func() bool {
				return a.TypewriterMode.Get() && a.ViewMode.Get() == app.ModeLive && a.ImmersiveMode.Get()
			}, func(on, _ bool) {
				if tab.Editor.Typewriter == on {
					return
				}
				tab.Editor.Typewriter = on
				edEl.Relayout()
			})
			// 将留白附在最后一行之后，使它随正文滚动
			type paddingState struct {
				version uint64
				mode    app.ViewMode
			}
			ui.Watch(func() paddingState {
				return paddingState{tab.Editor.Version(), a.ViewMode.Get()}
			}, func(state, _ paddingState) {
				if live != nil && state.mode == app.ModeLive {
					return
				}
				last := tab.Editor.Buffer.LineCount() - 1
				blocks := tab.Editor.Blocks()
				if len(blocks) == 1 && blocks[0].Line == last {
					return
				}
				tab.Editor.SetBlocks([]editor.Block{liveBottomPadding(last)})
				edEl.Relayout()
			})
			if live != nil {
				live.mountReaderMenus(wrap, edEl, func() bool { return a.ViewMode.Peek() == app.ModeLive }, func() {
					stopOutlineScroll()
					c.Post(func() { editScroll.Set(float32(tab.Editor.ScrollY())) })
				})
				ui.Show(func() bool { return a.ViewMode.Get() == app.ModeLive }, func() {
					live.mount(c, edEl, readerWidth, immersive, editScroll)
				})
			}
			advanceOutline := func(progress float32) {
				if scrollOutline != nil {
					scrollOutline(progress)
					if progress == 1 {
						scrollOutline = nil
					}
				}
			}
			ui.Watch(outlineMotion.Get, func(progress, _ float32) {
				advanceOutline(progress)
			})
			vb.editOutline = func(line int) {
				if live != nil {
					live.finishTableMotion()
				}
				stopOutlineScroll()
				ed := tab.Editor
				start := ed.ScrollY()
				ed.GoTo(editor.Pos{Line: line})
				edEl.Relayout()
				caret, ok := ed.Rect(ed.Cursor())
				if !ok || (caret.Y >= 0 && float64(caret.Y+caret.H) <= ed.ViewportHeight()) {
					return
				}
				height := ed.ViewportHeight()
				end := float64(caret.Y) + ed.ScrollY() + float64(caret.H)/2 - height/2
				minY, maxY := ed.ScrollRange()
				end = max(minY, min(end, maxY))
				// 取消编辑器自动定位，用同一条动画曲线滚动到光标
				ed.SetScrollY(start)
				scrollOutline = func(progress float32) {
					scrollTo(float32(start + (end-start)*float64(progress)))
				}
				outlineMotion.Jump(0)
				outlineMotion.Set(1)
				if outlineMotion.Peek() == 1 {
					advanceOutline(1)
				}
			}
			ui.OnCleanup(func() { vb.editOutline = nil })
			if a.RenamingPath.Peek() == "" && a.FileTreeFocus.Peek() == "" && !vb.fileTree.FocusWithin() {
				edEl.Focus()
			}
			if urlCtrl != nil {
				urlCtrl.el = edEl
				edEl.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
					urlCtrl.drawUnderlines(p, bounds)
					if live != nil && a.ViewMode.Peek() == app.ModeLive {
						live.drawTableBorders(p, bounds)
						live.drawQuoteRails(p, bounds)
						live.drawCodeRails(p, bounds)
						live.drawStrikes(p, bounds)
						live.drawDragLine(p, bounds)
					}
				})
			}
		})
	})
}

func previewTabView(
	a *app.App,
	tab *app.Tab,
	vb *viewBridge,
	readerWidth func() float32,
	immersive *ui.Animated,
) {
	state := tab.PreviewScroll
	source := ui.NewMemo(func() string { return mdxmd.NormalizePreviewMarkdown(tab.PreviewText.Get()) })
	layoutMode := ui.NewMemo(func() previewLayout {
		tab.PreviewEpoch.Get()
		return previewLayoutFor(source.Peek())
	})

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(lightPalette.EditorBg)).Children(func() {
		ui.DynamicOn(layoutMode.Get, func(layout previewLayout) {
			if layout == previewLarge {
				previewMarkdownContent(a, tab, vb, readerWidth, immersive, source.Get, state, ui.Element{}, layout, s.Of())
				return
			}

			var scrollEl ui.Element
			pose, onScroll := readerElasticScroll(func() readerScrollMetrics {
				return readerScrollMetrics{y: state.Y(), maxY: state.MaxY(), height: scrollEl.LayoutBounds().H}
			}, func(y float32) {
				state.ScrollTo(0, y)
			}, nil)
			ui.ScrollView().
				Ref(&scrollEl).
				TrackScroll(state).
				ScrollbarAxes(true, false).
				OnScroll(func(ev ui.ScrollEvent) bool {
					if layout == previewDense && ev.DY != 0 && ev.Mods&ui.Shift == 0 {
						if mount := vb.mounts[tab.ID]; mount != nil && mount.pinnedHeading >= 0 {
							mount.jumping = false
							mount.pinnedHeading = -1
							mount.pinnedSeen = false
							if mount.jumpCancel != nil {
								mount.jumpCancel()
								mount.jumpCancel = nil
							}
						}
					}
					return onScroll(ev)
				}).
				Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
				).Children(func() {
				previewMarkdownContent(a, tab, vb, readerWidth, immersive, source.Get, state, scrollEl, layout, pose)
			})
		})
	})
}

// previewLayoutFor 同时考虑正文字节数与可独立挂载的内容块数
func previewLayoutFor(source string) previewLayout {
	if len(source) >= previewVirtualizeAfterBytes {
		return previewLarge
	}
	if strings.Count(source, "\n")+1 < min(previewVirtualizeAfterBlocks, previewVirtualizeListItems) {
		return previewPlain
	}
	doc := parser.New(mdxmd.PreviewExtensions)
	doc.Set(source)
	rows := 0
	for i := 1; i < doc.Len(); i = doc.Block(i).Next {
		rows++
		if block := doc.Block(i); block.Kind == parser.List {
			items := 0
			for j := i + 1; j < block.Next; j = doc.Block(j).Next {
				items++
			}
			if items >= previewVirtualizeListItems {
				rows += items - 1
			}
		}
		// MyGo 的外层 ScrollView 一次最多容纳 4096 个列表行
		if rows > previewMaxOuterListRows {
			return previewPlain
		}
	}
	if rows >= previewVirtualizeAfterBlocks {
		return previewDense
	}
	return previewPlain
}

func previewMarkdownContent(
	a *app.App,
	tab *app.Tab,
	vb *viewBridge,
	readerWidth func() float32,
	immersive *ui.Animated,
	source func() string,
	state *ui.ScrollState,
	viewportEl ui.Element,
	layout previewLayout,
	pose s.Attr,
) {
	c := ui.Current()
	virtual := layout != previewPlain
	contentStyle := []s.Attr{
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Padding(readerTopPadding, previewHorizontalPadding, readerBottomPadding, previewHorizontalPadding),
		s.PaddingTop(func() float32 {
			return readerTopPaddingFor(immersive.Get(), c.Size().Get().Height)
		}),
	}
	if layout == previewLarge {
		contentStyle = append(contentStyle, s.Height(s.Fill), s.MinHeight(0))
	} else {
		contentStyle = append(contentStyle, pose)
	}
	ui.Box().Style(contentStyle...).Children(func() {
		textStyle := []s.Attr{
			s.Width(s.Fill),
			s.MaxWidth(func() float32 {
				return readerTextMaxWidth(readerWidth(), immersive.Get(), previewHorizontalPadding)
			}),
		}
		if layout == previewLarge {
			textStyle = append(textStyle, s.Height(s.Fill), s.MinHeight(0))
		}
		ui.Box().Style(textStyle...).Children(func() {
			ui.DynamicOn(tab.PreviewEpoch.Get, func(_ uint64) {
				mount := &previewMount{
					sentinels:     make(map[int]*ui.Element),
					scrollEl:      viewportEl,
					virtual:       virtual,
					pinnedHeading: -1,
				}

				baseDir := filepath.Dir(tab.Path)
				onLink := func(dest string) {
					if encoded, ok := strings.CutPrefix(dest, "#"+mdxmd.PreviewFootnoteAnchorPrefix); ok {
						if label, err := url.PathUnescape(encoded); err == nil {
							dest = "#" + mdxmd.PreviewFootnoteAnchorPrefix + label
						}
					}
					switch {
					case strings.HasPrefix(dest, "#"):
						if mount.view != nil {
							mount.view.ScrollToAnchor(dest)
						}
					case ui.SafeToOpen(dest):
						c.OpenURL(dest)
					}
				}

				th := markdownTheme()
				anchorBlock := func(d *parser.Document, name string) int {
					if label, ok := strings.CutPrefix(name, mdxmd.PreviewFootnoteAnchorPrefix); ok {
						if idx, found := d.Footnote(label); found {
							return idx
						}
						return -1
					}
					return mdxmd.ResolveAnchorBlock(d, tab.Outline.Peek(), name)
				}
				onChangeLang := func(sourceLine int, newLang string) bool {
					return a.SetCodeBlockLanguage(tab, sourceLine, newLang)
				}
				initialHeading := tab.ActiveHeading.Peek()
				registerSentinel := func(ord int) {
					el := new(ui.Element)
					ui.Box().Ref(el).Role(ui.RoleNone).Style(s.Height(0))
					mount.sentinels[ord] = el
					if at, found := slices.BinarySearch(mount.sentinelOrds, ord); !found {
						mount.sentinelOrds = slices.Insert(mount.sentinelOrds, at, ord)
					}
					if ord == initialHeading {
						// 在首帧布局时定位，也适用于列表内的标题
						initialHeading = -1
						el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
					}
					ui.OnCleanup(func() {
						if mount.sentinels[ord] == el {
							delete(mount.sentinels, ord)
							if at, found := slices.BinarySearch(mount.sentinelOrds, ord); found {
								mount.sentinelOrds = slices.Delete(mount.sentinelOrds, at, at+1)
							}
						}
					})
				}

				var activeDoc *parser.Document
				var activeSource string
				var noteNumbers map[string]int
				footnoteNumber := func(label string) int {
					if activeDoc == nil {
						return 0
					}
					if noteNumbers == nil {
						noteNumbers = indexFootnoteNumbers(activeDoc)
					}
					return noteNumbers[parser.NormalizeLabel(label)]
				}

				ctx := &previewRenderCtx{
					th:         th,
					images:     vb.images,
					math:       vb.math,
					mermaid:    vb.mermaid,
					baseDir:    baseDir,
					ownsSource: true,
					onLink:     onLink,
					onFootnote: func(label string) {
						if mount.view != nil {
							mount.view.ScrollToAnchor(mdxmd.PreviewFootnoteAnchorPrefix + label)
						}
					},
					footnoteNumber:          footnoteNumber,
					onChangeLang:            onChangeLang,
					registerHeadingSentinel: registerSentinel,
					anchorBlock:             anchorBlock,
				}
				opts := buildPreviewMarkdownOptions(ctx, false)
				opts.VirtualizeAfter = 0
				if virtual {
					opts.VirtualizeAfter = 1
				}
				opts.VirtualizeInScrollView = layout == previewDense
				baseBlock := opts.Block
				opts.Block = func(d *parser.Document, i int) bool {
					if activeDoc != d || activeSource != d.Source() {
						activeDoc = d
						activeSource = d.Source()
						noteNumbers = nil
					}
					return baseBlock(d, i)
				}

				mount.view = markdown.View(source, opts)
				mount.view.Style(s.LetterSpacing(markdownLetterSpacing))
				if virtual {
					if layout == previewLarge {
						mount.scrollEl = mount.view.Element
					}
					if initialHeading >= 0 {
						mount.jumping = true
						mount.pinnedHeading = initialHeading
						mount.pinnedSeen = false
						mount.jumpCancel = c.After(outlineScrollMotion.Duration, func() {
							mount.jumping = false
						})
						c.After(0, func() {
							if !mount.view.ScrollToAnchor(mdxmd.OutlineAnchor(initialHeading), outlineScrollMotion) {
								mount.jumping = false
							}
						})
					}
				}
				if layout == previewLarge {
					ui.Watch(mount.view.VisibleSeq().Get, func(_, _ int) {
						if mount.jumping {
							return
						}
						updatePreviewActiveHeading(tab, mount, false)
					})
				} else {
					// 监听滚动位置与内容高度，同步当前大纲标题
					type scrollSample struct {
						y, maxY   float32
						scrolling bool
						visible   int
					}
					ui.Watch(func() scrollSample {
						sample := scrollSample{
							y:         state.Y(),
							maxY:      state.MaxY(),
							scrolling: state.Scrolling(),
						}
						if virtual {
							sample.visible = mount.view.VisibleSeq().Get()
						}
						return sample
					}, func(next, prev scrollSample) {
						// 大纲点击触发的滚动经过其他标题时，保留已点选的标题
						if next.scrolling {
							if virtual && mount.headingInViewport(mount.pinnedHeading) {
								mount.pinnedSeen = true
							}
							return
						}
						updatePreviewActiveHeading(tab, mount, prev.scrolling && next.y == next.maxY)
					})
				}
				vb.mounts[tab.ID] = mount
				ui.OnCleanup(func() {
					if mount.jumpCancel != nil {
						mount.jumpCancel()
					}
					if vb.mounts[tab.ID] == mount {
						delete(vb.mounts, tab.ID)
					}
				})
			})
		})
	})
}

// nestedPreviewMarkdownView keeps document-wide links resolved in the fragment.
func nestedPreviewMarkdownView(src string, ctx *previewRenderCtx) {
	src = mdxmd.LinkInheritedFootnotes(src, ctx.footnoteNumber)
	if ctx.refDefs != "" && strings.Contains(src, "[") {
		src += "\n\n" + ctx.refDefs
	}
	v := markdown.View(src, buildPreviewMarkdownOptions(ctx, true))
	v.Style(s.LetterSpacing(markdownLetterSpacing))
}

func (mount *previewMount) headingInViewport(ord int) bool {
	if sent := mount.sentinels[ord]; sent != nil && sent.Valid() {
		viewport := mount.scrollEl.LayoutBounds()
		y := sent.LayoutBounds().Y
		return y >= viewport.Y && y < viewport.Y+viewport.H
	}
	return false
}

func updatePreviewActiveHeading(tab *app.Tab, mount *previewMount, landedAtBottom bool) {
	if !mount.scrollEl.Valid() || len(mount.sentinelOrds) == 0 {
		return
	}
	viewport := mount.scrollEl.LayoutBounds()
	if mount.virtual && mount.pinnedHeading >= 0 {
		if mount.headingInViewport(mount.pinnedHeading) {
			mount.pinnedSeen = true
			tab.ActiveHeading.Set(mount.pinnedHeading)
			return
		}
		if mount.jumping || !mount.pinnedSeen {
			return
		}
		mount.pinnedHeading = -1
		mount.pinnedSeen = false
	}
	topThreshold := viewport.Y + 20
	viewportBottom := viewport.Y + viewport.H
	if landedAtBottom && mount.headingInViewport(tab.ActiveHeading.Peek()) {
		return
	}

	firstAfter := sort.Search(len(mount.sentinelOrds), func(i int) bool {
		sent := mount.sentinels[mount.sentinelOrds[i]]
		return sent != nil && sent.Valid() && sent.LayoutBounds().Y > topThreshold
	})
	passedOrd, passedY := -1, float32(0)
	for i := firstAfter - 1; i >= 0; i-- {
		ord := mount.sentinelOrds[i]
		sent := mount.sentinels[ord]
		if sent == nil || !sent.Valid() {
			continue
		}
		passedOrd, passedY = ord, sent.LayoutBounds().Y
		break
	}
	visibleOrd := -1
	for i := firstAfter; i < len(mount.sentinelOrds); i++ {
		ord := mount.sentinelOrds[i]
		sent := mount.sentinels[ord]
		if sent == nil || !sent.Valid() {
			continue
		}
		y := sent.LayoutBounds().Y
		if y < viewportBottom {
			visibleOrd = ord
		}
		break
	}
	// 上一标题仍在视口内时保留高亮，离开后由首个可见标题接管
	if passedOrd >= 0 && passedY >= viewport.Y {
		tab.ActiveHeading.Set(passedOrd)
	} else if visibleOrd >= 0 {
		tab.ActiveHeading.Set(visibleOrd)
	} else if passedOrd >= 0 {
		tab.ActiveHeading.Set(passedOrd)
	}
}

func buildPreviewMarkdownOptions(ctx *previewRenderCtx, shareSelection bool) *markdown.Options {
	th := ctx.th
	return &markdown.Options{
		Theme:               th,
		Extensions:          mdxmd.PreviewExtensions,
		VirtualizeAfter:     previewVirtualizeAfterBytes,
		VirtualizeListItems: previewVirtualizeListItems,
		LoadImage:           ctx.images.MarkdownLoader(ctx.baseDir),
		AnchorBlock:         ctx.anchorBlock,
		ShareSelection:      shareSelection,
		Item: func(d *parser.Document, list, item, ordinal int) bool {
			listBlockItemView(d, list, item, ordinal, ctx)
			return true
		},
		Math: func(tex string) {
			displayMathView(ctx.math, th, tex)
		},
		InlineMath: func(tex string, size float32) (markdown.InlineObject, bool) {
			return inlineMathObject(ctx.math, th.Text, tex, size)
		},
		Code: map[string]func(*markdown.CodeBlockView){
			"mermaid": func(b *markdown.CodeBlockView) {
				mermaidBlockView(b, ctx.mermaid, th)
			},
		},
		CodeBlock: func(b *markdown.CodeBlockView) {
			if _, syn := mdxmd.NormalizeCodeLanguage(b.Language); syn == "mermaid" {
				mermaidBlockView(b, ctx.mermaid, th)
				return
			}
			codeBlockView(b, th, ctx.onChangeLang)
		},
		Block: func(d *parser.Document, i int) bool {
			ctx.prepareDocument(d)
			b := d.Block(i)
			switch b.Kind {
			case parser.Frontmatter:
				frontmatterBlockView(b.Info(), d.Lines(i), th)
				return true
			case parser.Heading:
				if !shareSelection && ctx.registerHeadingSentinel != nil {
					ctx.registerHeadingSentinel(ctx.headingOrdinal(i))
				}
				if mdxmd.HasRichInlineHTML(d, i) {
					richInlineBlockView(d, i, ctx)
					return true
				}
				return false
			case parser.List:
				listBlockView(d, i, mdxmd.ListDepth(d, i), ctx)
				return true
			case parser.Paragraph:
				if blk, ok := mdxmd.ExtractImageBlock(d, i); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink, ctx.onMediaLoad)
					return true
				}
				if mdxmd.HasRichInlineHTML(d, i) {
					richInlineBlockView(d, i, ctx)
					return true
				}
			case parser.Table:
				gfmTableBlockView(d, i, ctx)
				return true
			case parser.HTMLBlock:
				raw := d.Lines(i)
				if det, ok := mdxmd.ParseDetailsBlock(raw); ok {
					detailsBlockView(det, ctx.sourceLineAt(b.Start), ctx)
					return true
				}
				if tbl, ok := mdxmd.ParseHTMLTable(raw); ok {
					previewTableView(tbl, nil, ctx)
					return true
				}
				if blk, ok := mdxmd.ExtractImageBlock(d, i); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink, ctx.onMediaLoad)
					return true
				}
			}
			return false
		},
	}
}

// prepareDocument 为当前解析文档建立行与标题索引，并只从顶层文档提取引用定义
func (ctx *previewRenderCtx) prepareDocument(d *parser.Document) {
	src := d.Source()
	if ctx.doc == d && ctx.docSource == src {
		return
	}
	ctx.doc = d
	ctx.docSource = src
	ctx.lineIndex = mdxmd.NewSourceIndex(ctx.docSource)
	ctx.headingOrdinals = mdxmd.HeadingOrdinals(d)
	if !ctx.ownsSource || (ctx.sourcePrepared && ctx.refSource == ctx.docSource) {
		return
	}
	ctx.refDefs = mdxmd.ExtractLinkRefDefs(ctx.docSource)
	ctx.refSource = ctx.docSource
	ctx.sourcePrepared = true
}

func (ctx *previewRenderCtx) sourceLineAt(off int) int {
	if ctx.lineIndex == nil {
		return 1
	}
	return ctx.lineIndex.LineAt(off)
}

func (ctx *previewRenderCtx) headingOrdinal(blockIdx int) int {
	if blockIdx >= 0 && blockIdx < len(ctx.headingOrdinals) {
		return ctx.headingOrdinals[blockIdx]
	}
	return 0
}

func (ctx *previewRenderCtx) nestedDocument() previewRenderCtx {
	child := *ctx
	child.ownsSource = false
	child.doc = nil
	child.docSource = ""
	child.lineIndex = nil
	child.headingOrdinals = nil
	return child
}

func indexFootnoteNumbers(d *parser.Document) map[string]int {
	nums := make(map[string]int)
	n := 0
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind != parser.FootnoteDefinition {
			continue
		}
		key := parser.NormalizeLabel(b.Label())
		if _, exists := nums[key]; !exists {
			n++
			nums[key] = n
		}
	}
	return nums
}
