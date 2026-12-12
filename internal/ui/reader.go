package ui

import (
	"net/url"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
	"mdx/internal/media"
)

// previewRenderCtx carries shared per-tab preview callbacks and renderers
// across top-level markdown.View, custom list views, and <details> bodies.
type previewRenderCtx struct {
	th                      *markdown.Theme
	images                  *media.Loader
	math                    *media.MathRenderer
	mermaid                 *media.MermaidRenderer
	baseDir                 string
	refDefs                 string
	onLink                  func(dest string)
	onFootnote              func(label string)
	footnoteNumber          func(label string) int
	onChangeLang            func(sourceLine int, newLang string) bool
	registerHeadingSentinel func(ord int)
	anchorBlock             func(d *parser.Document, name string) int
}

// previewMount 保存单个标签在预览模式下的独立渲染上下文。
type previewMount struct {
	view      *markdown.ViewElement
	sentinels map[int]*ui.Element
	scrollEl  ui.Element
}

const (
	readerTopPadding               float32 = 16
	readerImmersiveTopPaddingRatio float32 = 0.08
	readerTopFadeOverlap           float32 = 32
	editorHorizontalPadding        float32 = 28
	previewHorizontalPadding       float32 = 36
	readerNormalTextMaxWidth       float32 = 820
	readerImmersiveTextMaxWidth    float32 = 900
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
	fadeHeight := readerTopFadeHeightFor(immersive, windowHeight)
	scrollPastTop := max(0, scrollY-readerTopPaddingFor(immersive, windowHeight))
	return immersive * min(1, scrollPastTop/fadeHeight)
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

			// Watch editor state version to reconcile text changes (dirty/outline) and cursor heading.
			ui.Watch(tab.Editor.Version, func(_, _ uint64) {
				a.SyncTabText(tab)
			})

			editScroll := ui.NewSignal(float32(tab.Editor.ScrollY()))
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				conflictBannerView(a, tab)
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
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
					readerBottomEdge()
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
	previewBottomPadding   = 28
)

// readerBottomEdge 让靠近窗口底部的正文渐隐到阅读区背景
func readerBottomEdge() {
	c := ui.Current()
	ui.Show(func() bool { return !c.Preferences().ReduceTransparency }, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(readerBottomFadeHeight),
			ui.GradientFill(ui.LinearGradient{
				From: lightPalette.EditorBg.Alpha(0), To: lightPalette.EditorBg, Angle: 180,
			}),
		).IgnoreInput(true)
	})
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

// editorBindings unbinds Cmd/Ctrl+Shift+Enter from the code editor so the immersive mode shortcut bubbles cleanly.
var editorBindings = []editor.Binding{
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyEnter, Command: editor.NoCommand},
}

func configureEditor(ed *editor.State, baseTheme *ui.Theme) {
	ed.SoftWrap = true
	ed.LineNumbers = editor.LineNumbersOff
	ed.NoFolding = true
	ed.NoIndentGuides = true
	ed.NoActiveLine = true
	ed.NoScrollPastEnd = true
	ed.NoScrollbars = true
	ed.Theme = editorTheme(baseTheme)
	ed.Font = editor.Font{Size: 15.5}
	ed.LineHeight = 1.65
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

	var urlCtrl *markdownURLController
	if isMarkdownEditor(tab.Editor) {
		urlCtrl = newMarkdownURLController(tab.Editor, c.OpenURL)
		urlCtrl.attach()
		ui.OnCleanup(urlCtrl.detach)
	}
	baseInput := tab.Editor.OnInput
	tab.Editor.OnInput = func(ev editor.InputEvent) bool {
		handled := baseInput != nil && baseInput(ev)
		if editorInputMayMoveViewport(ev.Kind) {
			c.Post(func() {
				editScroll.Set(float32(tab.Editor.ScrollY()))
			})
		}
		return handled
	}
	ui.OnCleanup(func() {
		tab.Editor.OnInput = baseInput
	})

	var edEl ui.Element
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
		tab.Editor.SetScrollY(float64(y))
		editScroll.Set(y)
		edEl.Relayout()
	}
	pose, onScroll := readerElasticScroll(read, scrollTo)
	viewport.OnScroll(func(ev ui.ScrollEvent) bool {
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
		next := min(m.maxY, max(0, m.y+ev.DY))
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
		if urlCtrl != nil {
			wrap.OnHover(func(in bool) {
				if !in {
					urlCtrl.leave()
				}
			})
		}
		wrap.Children(func() {
			edEl = editor.View(tab.Editor).
				Style(s.Width(s.Fill), s.Height(s.Fill))
			if a.RenamingPath.Peek() == "" && a.FileTreeFocus.Peek() == "" && !vb.fileTree.FocusWithin() {
				edEl.Focus()
			}
			if urlCtrl != nil {
				urlCtrl.el = edEl
				edEl.DrawOver(urlCtrl.drawUnderlines)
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
	c := ui.Current()
	var scrollEl ui.Element
	state := tab.PreviewScroll
	pose, onScroll := readerElasticScroll(func() readerScrollMetrics {
		return readerScrollMetrics{y: state.Y(), maxY: state.MaxY(), height: scrollEl.LayoutBounds().H}
	}, func(y float32) {
		state.ScrollTo(0, y)
	})

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(lightPalette.EditorBg)).Children(func() {
		ui.ScrollView().
			Ref(&scrollEl).
			TrackScroll(state).
			ScrollbarAxes(true, false).
			OnScroll(onScroll).
			Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
			).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(readerTopPadding, previewHorizontalPadding, previewBottomPadding, previewHorizontalPadding),
				s.PaddingTop(func() float32 {
					return readerTopPaddingFor(immersive.Get(), c.Size().Get().Height)
				}),
				pose,
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.MaxWidth(func() float32 {
						return readerTextMaxWidth(readerWidth(), immersive.Get(), previewHorizontalPadding)
					}),
				).Children(func() {
					ui.DynamicOn(tab.PreviewEpoch.Get, func(_ uint64) {
						mount := &previewMount{
							sentinels: make(map[int]*ui.Element),
							scrollEl:  scrollEl,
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
						registerSentinel := func(ord int) {
							el := new(ui.Element)
							ui.Box().Ref(el).Role(ui.RoleNone).Style(s.Height(0))
							mount.sentinels[ord] = el
							ui.OnCleanup(func() {
								if mount.sentinels[ord] == el {
									delete(mount.sentinels, ord)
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
							th:      th,
							images:  vb.images,
							math:    vb.math,
							mermaid: vb.mermaid,
							baseDir: baseDir,
							onLink:  onLink,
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
						baseBlock := opts.Block
						opts.Block = func(d *parser.Document, i int) bool {
							if activeDoc != d || activeSource != d.Source() {
								activeDoc = d
								activeSource = d.Source()
								noteNumbers = nil
							}
							return baseBlock(d, i)
						}

						mount.view = markdown.View(func() string {
							return mdxmd.NormalizePreviewMarkdown(tab.PreviewText.Get())
						}, opts)
						mount.view.Style(s.LetterSpacing(markdownLetterSpacing))
						vb.mounts[tab.ID] = mount
						ui.OnCleanup(func() {
							if vb.mounts[tab.ID] == mount {
								delete(vb.mounts, tab.ID)
							}
						})

						if ord := tab.ActiveHeading.Peek(); ord >= 0 {
							mount.view.ScrollToAnchor(mdxmd.OutlineAnchor(ord))
						}

						// Watch committed scroll offset & content height changes to sync active outline heading.
						type scrollSample struct {
							y    float32
							maxY float32
						}
						ui.Watch(func() scrollSample {
							return scrollSample{
								y:    tab.PreviewScroll.Y(),
								maxY: tab.PreviewScroll.MaxY(),
							}
						}, func(_, _ scrollSample) {
							updatePreviewActiveHeading(tab, mount)
						})
					})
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

func updatePreviewActiveHeading(tab *app.Tab, mount *previewMount) {
	if !mount.scrollEl.Valid() || len(mount.sentinels) == 0 {
		return
	}
	topThreshold := mount.scrollEl.Bounds().Y + 20
	bestOrd := -1
	bestY := float32(-1e9)
	for ord, sent := range mount.sentinels {
		if !sent.Valid() {
			continue
		}
		y := sent.Bounds().Y
		if y <= topThreshold && (bestOrd == -1 || y > bestY || (y == bestY && ord > bestOrd)) {
			bestOrd = ord
			bestY = y
		}
	}
	if bestOrd >= 0 {
		tab.ActiveHeading.Set(bestOrd)
	}
}

func buildPreviewMarkdownOptions(ctx *previewRenderCtx, shareSelection bool) *markdown.Options {
	th := ctx.th
	return &markdown.Options{
		Theme:          th,
		Extensions:     mdxmd.PreviewExtensions,
		LoadImage:      ctx.images.MarkdownLoader(ctx.baseDir),
		AnchorBlock:    ctx.anchorBlock,
		ShareSelection: shareSelection,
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
			b := d.Block(i)
			switch b.Kind {
			case parser.Frontmatter:
				frontmatterBlockView(b.Info(), d.Lines(i), th)
				return true
			case parser.Heading:
				if !shareSelection && ctx.registerHeadingSentinel != nil {
					ctx.registerHeadingSentinel(mdxmd.HeadingOrdinal(d, i))
				}
				if mdxmd.HasRichInlineHTML(d, i) {
					richInlineBlockView(d, i, ctx)
					return true
				}
				return false
			case parser.List:
				listCtx := *ctx
				if listCtx.refDefs == "" {
					listCtx.refDefs = mdxmd.ExtractLinkRefDefs(d.Source())
				}
				listBlockView(d, i, mdxmd.ListDepth(d, i), &listCtx)
				return true
			case parser.Paragraph:
				if blk, ok := mdxmd.ExtractImageBlock(d, i); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink)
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
					detCtx := *ctx
					if detCtx.refDefs == "" {
						detCtx.refDefs = mdxmd.ExtractLinkRefDefs(d.Source())
					}
					detailsBlockView(det, mdxmd.SourceLineAt(d.Source(), b.Start), &detCtx)
					return true
				}
				if tbl, ok := mdxmd.ParseHTMLTable(raw); ok {
					tableCtx := *ctx
					if tableCtx.refDefs == "" {
						tableCtx.refDefs = mdxmd.ExtractLinkRefDefs(d.Source())
					}
					previewTableView(tbl, nil, &tableCtx)
					return true
				}
				if blk, ok := mdxmd.ExtractImageBlock(d, i); ok {
					imageBlockView(ctx.images, ctx.baseDir, blk, ctx.onLink)
					return true
				}
			}
			return false
		},
	}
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
