package ui

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/ywxzm03/Miora/internal/markdownview"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/media"
	"github.com/ywxzm03/Miora/internal/settings"
)

// previewRenderCtx 在顶层视图、列表和 details 内容之间共享 Markdown 渲染依赖。
type previewRenderCtx struct {
	th           *markdown.Theme
	images       *media.Loader
	math         *media.MathRenderer
	mermaid      *media.MermaidRenderer
	baseDir      string
	refDefs      string
	doc          *parser.Document
	docSource    string
	lineIndex    *mdxmd.SourceIndex
	onLink       func(dest string)
	onChangeLang func(sourceLine int, newLang string) bool
	onMediaLoad  func()
}

const (
	readerTopPadding               float32 = 16
	readerImmersiveTopPaddingRatio float32 = 0.08
	readerTopFadeOverlap           float32 = 32
	editorHorizontalPadding        float32 = 28
	previewVirtualizeAfterBytes            = 128 << 10
	previewVirtualizeListItems             = 200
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

func readerWrapWidth(windowWidth, readerWidth float32, readingWidth int) float32 {
	textWidth := float32(readingWidth) * (windowWidth / DefaultWindowWidth)
	return min(readerWidth, textWidth+2*editorHorizontalPadding)
}

// viewportHeadingOrdinal 按视口上方阅读基准线定位当前所处标题序号
func viewportHeadingOrdinal(tab *app.Tab) int {
	idx := tab.Outline.Peek()
	if len(idx.Items) == 0 {
		return -1
	}
	ed := tab.Editor
	if idx.Version != ed.Buffer.Version() {
		return tab.ActiveHeading.Peek()
	}
	anchorY := ed.ScrollY() + min(ed.ViewportHeight()*0.22, 120)
	pos := sort.Search(len(idx.Items), func(i int) bool {
		return ed.LineTop(idx.Items[i].SourceLine-1) > anchorY
	})
	if pos == 0 {
		return -1
	}
	return idx.Items[pos-1].Ordinal
}

func editorInputIsTyping(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputText {
		return true
	}
	if ev.Kind != editor.InputKeyDown || ev.Mods&(ui.Cmd|ui.Ctrl|ui.Alt) != 0 {
		return false
	}
	switch ev.Key {
	case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyTab:
		return true
	}
	return false
}

func readerPaneView(a *app.App, vb *viewBridge, readerWidth func() float32, immersive *ui.Animated) {
	c := ui.Current()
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
			typing := ui.NewSignal(false)
			var cancelTyping func()
			clearTyping := func() {
				if cancelTyping != nil {
					cancelTyping()
					cancelTyping = nil
				}
				typing.Set(false)
			}
			markTyping := func() {
				typing.Set(true)
				if cancelTyping != nil {
					cancelTyping()
				}
				cancelTyping = c.After(immersiveTypingIdleDelay, func() {
					cancelTyping = nil
					typing.Set(false)
				})
			}
			ui.OnCleanup(clearTyping)

			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				conflictBannerView(a, tab)
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).DrawOver(func(p *ui.Painter, r ui.Rect) {
					m := editorReaderScroll(tab.Editor, r.H)
					drawReaderBottomEdge(p, r, m.maxY-m.y)
				}).Children(func() {
					readerTabView(a, tab, vb, readerWidth, immersive, editScroll, markTyping, clearTyping)
					readerTopEdgeFade(immersive, func() float32 {
						return editScroll.Get()
					})
				})
			})
			immersiveOutlineView(a, tab, vb, readerWidth, immersive, typing)
		})
	})
}

// readerTopEdgeFade 在正文离开文档顶部后，将靠近窗口顶部的文字渐隐到背景
func readerTopEdgeFade(immersive *ui.Animated, scrollY func() float32) {
	c := ui.Current()
	fadeHeight := func() float32 {
		return readerTopFadeHeightFor(immersive.Get(), c.Size().Get().Height)
	}
	// 用 Memo 缓存饱和后的透明度，避免离开顶部后每次滚轮都触发顶栏渐隐节点重算
	opacity := ui.NewMemo(func() float32 {
		return readerTopFadeOpacity(immersive.Get(), c.Size().Get().Height, scrollY())
	})
	ui.Show(func() bool {
		return opacity.Get() > 0 && !c.Preferences().ReduceTransparency
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(fadeHeight),
			s.ZIndex(1),
			s.Opacity(opacity.Get),
			ui.GradientFill(ui.LinearGradient{
				From: appPalette.EditorBg, To: appPalette.EditorBg.Alpha(0), Angle: 180,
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
		From: appPalette.EditorBg.Alpha(0), To: appPalette.EditorBg.Alpha(opacity), Angle: 180,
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
			s.Background(appPalette.ConflictBg),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderStyle(s.Solid),
			s.BorderColor(appPalette.ConflictBorder),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(func() string {
				if tab.Conflict.Get() == app.ConflictDeleted {
					return l10n.T("原文件已在磁盘被删除，保存将按原路径重新创建")
				}
				return l10n.T("磁盘文件已被其他程序修改，当前内存保留你的未保存更改")
			}).Style(s.FontSize(12.5), s.TextColor(appPalette.TextPrimary))

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Show(func() bool { return tab.Conflict.Get() == app.ConflictChanged }, func() {
					bannerButton(l10n.T("从磁盘重载"), func() { a.ReloadTab(tab) })
				})
				bannerButton(l10n.T("覆盖保存"), func() { a.ForceSaveTab(tab) })
			})
		})
	})
}

func bannerButton(label string, onClick func()) {
	ui.Box().Label(label).Role(ui.RoleButton).Style(
		s.Padding(4, 10),
		s.Radius(6),
		s.Background(appPalette.ControlBg),
		s.BorderWidth(1),
		s.BorderStyle(s.Solid),
		s.BorderColor(appPalette.ButtonBorder),
		controlElevation(),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(appPalette.ControlHoverBg), s.BorderColor(appPalette.ButtonBorderHover)),
		s.Pressed(s.Background(appPalette.ControlPressedBg), s.Scale(0.97)),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Weight(500)), s.TextColor(appPalette.TextPrimary))
	})
}

// editorBindings 解绑不需要的内置键位。
var editorBindings = []editor.Binding{
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyEnter, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Alt, Key: ui.KeyL, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand},
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyG, Command: editor.NoCommand},
	{Mods: ui.Cmd, Key: ui.KeyY, Command: editor.Redo},
}

var editorCursorMotion = &ui.Animation{
	Duration: 160 * time.Millisecond,
	Ease:     ui.EaseOut,
}

func applyEditorTypography(ed *editor.State, gen settings.GeneralConfig) {
	gen = gen.Normalized()
	ed.Font = editor.Font{
		Family: editorFontFamily(gen.FontFamily),
		Size:   float32(gen.FontSize),
	}
	ed.LineHeight = gen.LineHeight
	if gen.CursorMotion {
		ed.CursorMotion = editorCursorMotion
	} else {
		ed.CursorMotion = nil
	}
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
	ed.RenderFindBar = renderEditorFindBar
	applyEditorTypography(ed, settings.DefaultGeneral())
	ed.Bindings = editorBindings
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

func readerTabView(
	a *app.App,
	tab *app.Tab,
	vb *viewBridge,
	readerWidth func() float32,
	immersive *ui.Animated,
	editScroll *ui.Signal[float32],
	markTyping func(),
	clearTyping func(),
) {
	c := ui.Current()
	vb.detachEditor(tab.Editor)
	initialGeneral := a.Settings.Peek().General
	baseDefinition, baseLinkRange := tab.Editor.OnDefinition, tab.Editor.LinkRange
	configureEditor(tab.Editor, ui.Untrack(c.Theme))
	applyEditorTypography(tab.Editor, initialGeneral)
	tab.Editor.Typewriter = a.TypewriterMode.Peek() && a.ImmersiveMode.Peek()
	baseOnScroll := tab.Editor.OnScroll

	outlineMotion := ui.NewAnimated(1, outlineScrollMotion)
	var scrollOutline func(progress float32)
	stopOutlineScroll := func() {
		if scrollOutline != nil {
			scrollOutline = nil
			outlineMotion.Stop()
		}
	}
	syncViewportHeading := func() {
		if scrollOutline == nil && !tab.Editor.Typewriter && a.ImmersiveMode.Peek() {
			tab.ActiveHeading.Set(viewportHeadingOrdinal(tab))
		}
	}
	tab.Editor.OnScroll = func(y float64) {
		editScroll.Set(float32(y))
		clearTyping()
		syncViewportHeading()
	}

	var urlCtrl *markdownURLController
	var live *liveReader
	if isMarkdownEditor(tab.Editor) {
		urlCtrl = newMarkdownURLController(tab.Editor, c.OpenURL)
		urlCtrl.attach()
		tab.Editor.LinkRange = urlCtrl.linkRange
		live = newLiveReader(tab.Editor, &previewRenderCtx{
			th:     markdownThemeFor(initialGeneral),
			images: vb.images, math: vb.math, mermaid: vb.mermaid,
			baseDir: filepath.Dir(tab.Path), onLink: c.OpenURL,
			onChangeLang: func(line int, language string) bool {
				return a.SetCodeBlockLanguage(tab, line, language)
			},
		})
		tab.Editor.OnDefinition = live.followLink
		live.getSettings = a.Settings.Peek
	}
	baseInput := tab.Editor.OnInput
	baseInputPrefix := tab.Editor.InputPrefix
	baseComposition := tab.Editor.CompositionRange
	baseTransform := tab.Editor.TransformTypedText
	if live != nil {
		tab.Editor.InputPrefix = live.blockSeparatorInputPrefix
		tab.Editor.TransformTypedText = live.formatTypedText
		tab.Editor.CompositionRange = func(start, end int) (int, int) {
			start, end = live.keepBlocksAroundBlankLine(start, end)
			start, end = live.tableCompositionRange(start, end)
			if baseComposition != nil {
				return baseComposition(start, end)
			}
			return start, end
		}
	}
	tab.Editor.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputKeyDown {
			if id, ok := matchViewAction(a.Settings.Peek(), ev.Mods, ev.Key); ok {
				return runViewAction(a, id)
			}
		}
		movesViewport := editorInputMayMoveViewport(ev.Kind)
		if movesViewport {
			stopOutlineScroll()
		}
		if editorInputIsTyping(ev) {
			markTyping()
		} else if ev.Kind == editor.InputScroll {
			clearTyping()
		}
		handled := live != nil && live.input(ev)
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
	detached := false
	var extraCleanups []func()
	addCleanup := func(fn func()) {
		if fn != nil {
			extraCleanups = append(extraCleanups, fn)
		}
	}
	detach := vb.trackEditorDetach(tab.Editor, func() {
		detached = true
		for i := len(extraCleanups) - 1; i >= 0; i-- {
			extraCleanups[i]()
		}
		tab.Editor.OnInput = baseInput
		tab.Editor.InputPrefix = baseInputPrefix
		tab.Editor.CompositionRange = baseComposition
		tab.Editor.TransformTypedText = baseTransform
		tab.Editor.OnScroll = baseOnScroll
		tab.Editor.Typewriter = false
		if urlCtrl != nil {
			tab.Editor.OnDefinition, tab.Editor.LinkRange = baseDefinition, baseLinkRange
			urlCtrl.detach()
		}
	})
	ui.OnCleanup(detach)

	var edEl ui.Element
	var onScroll func(ui.ScrollEvent) bool
	viewport := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Background(appPalette.EditorBg),
		s.Overflow(s.Clip),
	)
	read := func() readerScrollMetrics {
		return editorReaderScroll(tab.Editor, viewport.LayoutBounds().H)
	}
	scrollTo := func(y float32) {
		scrollEditorTo(tab.Editor, editScroll, edEl.Relayout, viewport.Relayout, y)
		syncViewportHeading()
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
			live.finishImageDeleteMotion()
		}
		if ev.DY != 0 && ev.Mods&ui.Shift == 0 {
			stopOutlineScroll()
			clearTyping()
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
				return readerWrapWidth(c.Size().Get().Width, readerWidth(), a.Settings.Get().General.ReadingWidth)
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
					if live != nil && live.scrollTable(ev) {
						return true
					}
					if ev.DY != 0 && ev.Mods&ui.Shift == 0 {
						stopOutlineScroll()
						clearTyping()
						if urlCtrl != nil {
							urlCtrl.leave()
						}
					}
					return onScroll(ev)
				})
			ui.Watch(func() bool {
				return a.TypewriterMode.Get() && a.ImmersiveMode.Get()
			}, func(on, _ bool) {
				if detached || tab.Editor.Typewriter == on {
					return
				}
				tab.Editor.Typewriter = on
				edEl.Relayout()
			})
			ui.Watch(func() settings.GeneralConfig {
				return a.Settings.Get().General
			}, func(gen, prev settings.GeneralConfig) {
				if detached || gen == prev {
					return
				}
				applyEditorTypography(tab.Editor, gen)
				if live != nil {
					live.applyTypography(c, gen)
				} else {
					tab.Editor.Refresh()
				}
				edEl.Relayout()
			})
			// 将留白附在最后一行之后，使它随正文滚动
			ui.Watch(tab.Editor.Version, func(_, _ uint64) {
				if detached || live != nil {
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
				addCleanup(live.mountReaderMenus(wrap, edEl, func() {
					stopOutlineScroll()
					c.Post(func() { editScroll.Set(float32(tab.Editor.ScrollY())) })
				}))
				addCleanup(live.mount(c, edEl, readerWidth, immersive, editScroll))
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
			outlineGen := vb.setEditOutline(func(line int) {
				if live != nil {
					live.finishTableMotion()
					live.finishImageDeleteMotion()
				}
				stopOutlineScroll()
				ed := tab.Editor
				start := ed.ScrollY()
				ed.GoTo(editor.Pos{Line: line})
				ed.SetScrollY(start)
				edEl.Relayout()

				// 远处的折行在接近视口时才测量，滚动途中持续跟随标题的实际位置
				var previous float32
				scrollOutline = func(progress float32) {
					minY, maxY := ed.ScrollRange()
					current := ed.ScrollY()
					end := ed.LineTop(line)
					if ed.Typewriter {
						if caret, ok := ed.Rect(ed.Cursor()); ok {
							end = current + float64(caret.Y) + (float64(caret.H)-ed.ViewportHeight())/2
						}
					}
					end = max(minY, min(end, maxY))
					step := float64((progress - previous) / (1 - previous))
					previous = progress
					scrollTo(float32(current + (end-current)*step))
				}
				outlineMotion.Jump(0)
				outlineMotion.Set(1)
				if outlineMotion.Peek() == 1 {
					advanceOutline(1)
				}
			})
			ui.OnCleanup(func() { vb.clearEditOutline(outlineGen) })
			if a.RenamingPath.Peek() == "" && a.FileTreeFocus.Peek() == "" && !vb.fileTree.FocusWithin() && a.UnsavedPrompt.Peek() == nil && !vb.modalDialogOpen() {
				edEl.Focus()
			}
			if urlCtrl != nil {
				urlCtrl.refreshView = func() {
					edEl.Relayout()
					edEl.Repaint()
				}
				edEl.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
					urlCtrl.drawUnderlines(p, bounds)
					live.drawTableBorders(p, bounds)
					live.drawCodeFrames(p, bounds)
					live.drawQuoteRails(p, bounds)
					live.drawStrikes(p, bounds)
					live.drawDragLine(p, bounds)
				})
			}
		})
	})
}

// nestedPreviewMarkdownView keeps document-wide links resolved in the fragment.
func nestedPreviewMarkdownView(src string, ctx *previewRenderCtx) {
	if ctx.refDefs != "" && strings.Contains(src, "[") {
		src += "\n\n" + ctx.refDefs
	}
	v := markdown.View(src, buildPreviewMarkdownOptions(ctx))
	v.Style(s.LetterSpacing(markdownLetterSpacing))
}

func buildPreviewMarkdownOptions(ctx *previewRenderCtx) *markdown.Options {
	th := ctx.th
	return &markdown.Options{
		Theme:               th,
		Extensions:          mdxmd.PreviewExtensions,
		VirtualizeAfter:     previewVirtualizeAfterBytes,
		VirtualizeListItems: previewVirtualizeListItems,
		LoadImage:           ctx.images.MarkdownLoader(ctx.baseDir),
		ShareSelection:      true,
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
				if rawSVG, ok := mdxmd.ExtractSanitizedSVGBlock(raw); ok && svgBlockView(rawSVG) {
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

// prepareDocument 缓存当前片段到源码行的映射
func (ctx *previewRenderCtx) prepareDocument(d *parser.Document) {
	src := d.Source()
	if ctx.doc == d && ctx.docSource == src {
		return
	}
	ctx.doc = d
	ctx.docSource = src
	ctx.lineIndex = mdxmd.NewSourceIndex(ctx.docSource)
}

func (ctx *previewRenderCtx) sourceLineAt(off int) int {
	if ctx.lineIndex == nil {
		return 1
	}
	return ctx.lineIndex.LineAt(off)
}

func (ctx *previewRenderCtx) nestedDocument() previewRenderCtx {
	child := *ctx
	child.doc = nil
	child.docSource = ""
	child.lineIndex = nil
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
