package ui

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
)

// previewMount 保存单个标签在预览模式下的独立渲染上下文。
type previewMount struct {
	view      *markdown.ViewElement
	sentinels map[int]*ui.Element
	scrollEl  ui.Element
}

func readerPaneView(a *app.App, vb *viewBridge) {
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

			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				conflictBannerView(a, tab)
				ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Show(func() bool { return a.ViewMode.Get() == app.ModePreview }, func() {
						previewTabView(a, tab, vb)
					}, func() {
						editTabView(tab)
					})
				})
			})
		})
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
	ed.Theme = editorTheme(baseTheme)
	ed.Font = editor.Font{Size: 15.5}
	ed.LineHeight = 1.65
	ed.Bindings = editorBindings
}

func editTabView(tab *app.Tab) {
	c := ui.Current()
	configureEditor(tab.Editor, ui.Untrack(c.Theme))

	var urlCtrl *markdownURLController
	if isMarkdownEditor(tab.Editor) {
		urlCtrl = newMarkdownURLController(tab.Editor, c.OpenURL)
		urlCtrl.attach()
		ui.OnCleanup(urlCtrl.detach)
	}

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Background(lightPalette.EditorBg),
	).Children(func() {
		wrap := ui.Box().Style(
			s.Width(s.Fill),
			s.MaxWidth(860),
			s.Height(s.Fill),
			s.Padding(16, 28, 24, 28),
		)
		if urlCtrl != nil {
			wrap.OnHover(func(in bool) {
				if !in {
					urlCtrl.leave()
				}
			})
		}
		wrap.Children(func() {
			edEl := editor.View(tab.Editor).
				Style(s.Width(s.Fill), s.Height(s.Fill))
			edEl.Focus()
			if urlCtrl != nil {
				urlCtrl.el = edEl
				edEl.DrawOver(urlCtrl.drawUnderlines)
			}
		})
	})
}

func previewTabView(a *app.App, tab *app.Tab, vb *viewBridge) {
	var scrollEl ui.Element

	ui.ScrollView().
		Ref(&scrollEl).
		TrackScroll(tab.PreviewScroll).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(lightPalette.EditorBg),
		).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(16, 36, 48, 36),
		).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.MaxWidth(820)).Children(func() {
				ui.DynamicOn(tab.PreviewEpoch.Get, func(_ uint64) {
					mount := &previewMount{
						sentinels: make(map[int]*ui.Element),
						scrollEl:  scrollEl,
					}

					c := ui.Current()
					baseDir := filepath.Dir(tab.Path)
					onImageLink := func(dest string) {
						switch {
						case strings.HasPrefix(dest, "#"):
							if mount.view != nil {
								mount.view.ScrollToAnchor(dest)
							}
						case ui.SafeToOpen(dest):
							c.OpenURL(dest)
						}
					}

					// Per-tab independent Options: explicit GFM extensions, shared cached local/remote image loader,
					// zero-fork heading ordinal AnchorBlock, custom list styling, and 0-height heading sentinels for scroll-spy.
					th := markdownTheme()
					anchorBlock := func(d *parser.Document, name string) int {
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
					opts := &markdown.Options{
						Theme:       th,
						Extensions:  parser.GFM,
						LoadImage:   vb.images.MarkdownLoader(baseDir),
						AnchorBlock: anchorBlock,
						CodeBlock: func(b *markdown.CodeBlockView) {
							codeBlockView(b, th, onChangeLang)
						},
						Block: func(d *parser.Document, i int) bool {
							switch d.Block(i).Kind {
							case parser.Heading:
								registerSentinel(mdxmd.HeadingOrdinal(d, i))
								return false
							case parser.List:
								listBlockView(d, i, mdxmd.ListDepth(d, i), &listRenderCtx{
									th:                      th,
									images:                  vb.images,
									baseDir:                 baseDir,
									refDefs:                 mdxmd.ExtractLinkRefDefs(d.Source()),
									onImageLink:             onImageLink,
									onChangeLang:            onChangeLang,
									registerHeadingSentinel: registerSentinel,
									anchorBlock:             anchorBlock,
								})
								return true
							case parser.Paragraph, parser.HTMLBlock:
								if blk, ok := mdxmd.ExtractImageBlock(d, i); ok {
									imageBlockView(vb.images, baseDir, blk, onImageLink)
									return true
								}
							}
							return false
						},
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
