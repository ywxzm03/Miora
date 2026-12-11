package ui

import (
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"mdx/internal/app"
	mdxmd "mdx/internal/markdown"
)

// HeadingSentinel 记录预览模式下单个标题块的 0 高度坐标采样节点。
type HeadingSentinel struct {
	Ordinal int
	El      ui.Element
}

// PreviewMount 保存单个标签在预览模式下的独立渲染上下文。
type PreviewMount struct {
	Opts      *markdown.Options
	View      *markdown.ViewElement
	Sentinels map[int]*HeadingSentinel
	ScrollEl  ui.Element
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
						previewTabView(tab, vb)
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

func editTabView(tab *app.Tab) {
	c := ui.Current()
	baseTheme := ui.Untrack(c.Theme)
	tab.Editor.Theme = editorTheme(baseTheme)
	tab.Editor.Font = editor.Font{Size: 14.5}
	tab.Editor.LineHeight = 1.65
	tab.Editor.Bindings = editorBindings

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Background(lightPalette.EditorBg),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.MaxWidth(860),
			s.Height(s.Fill),
			s.Padding(16, 28, 24, 28),
		).Children(func() {
			editor.View(tab.Editor).
				Style(s.Width(s.Fill), s.Height(s.Fill)).
				Focus()
		})
	})
}

func previewTabView(tab *app.Tab, vb *viewBridge) {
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
					mount := &PreviewMount{
						Sentinels: make(map[int]*HeadingSentinel),
						ScrollEl:  scrollEl,
					}

					// Per-tab independent Options: explicit GFM extensions, local standalone images only,
					// zero-fork heading ordinal AnchorBlock and 0-height heading sentinels for scroll-spy.
					mount.Opts = &markdown.Options{
						Theme:      markdownTheme(),
						Extensions: parser.GFM,
						LoadImage:  markdown.FileImages(filepath.Dir(tab.Path)),
						AnchorBlock: func(d *parser.Document, name string) int {
							return mdxmd.ResolveAnchorBlock(d, tab.Outline.Peek(), name)
						},
						Block: func(d *parser.Document, i int) bool {
							if d.Block(i).Kind != parser.Heading {
								return false
							}
							ord := headingOrdinal(d, i)
							var el ui.Element
							ui.Box().Ref(&el).Role(ui.RoleNone).Style(s.Height(0))
							cur := &HeadingSentinel{Ordinal: ord, El: el}
							mount.Sentinels[ord] = cur
							ui.OnCleanup(func() {
								if mount.Sentinels[ord] == cur {
									delete(mount.Sentinels, ord)
								}
							})
							return false
						},
					}

					mount.View = markdown.View(tab.PreviewText, mount.Opts)
					vb.mounts[tab.ID] = mount
					ui.OnCleanup(func() {
						if vb.mounts[tab.ID] == mount {
							delete(vb.mounts, tab.ID)
						}
					})

					if ord := tab.ActiveHeading.Peek(); ord >= 0 {
						mount.View.ScrollToAnchor(mdxmd.OutlineAnchor(ord))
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

func headingOrdinal(d *parser.Document, blockIdx int) int {
	ord := 0
	for j := 1; j < blockIdx; j++ {
		if d.Block(j).Kind == parser.Heading {
			ord++
		}
	}
	return ord
}

func updatePreviewActiveHeading(tab *app.Tab, mount *PreviewMount) {
	if mount == nil || !mount.ScrollEl.Valid() || len(mount.Sentinels) == 0 {
		return
	}
	topThreshold := mount.ScrollEl.Bounds().Y + 20
	bestOrd := -1
	bestY := float32(-1e9)
	for ord, sent := range mount.Sentinels {
		if sent == nil || !sent.El.Valid() {
			continue
		}
		y := sent.El.Bounds().Y
		if y <= topThreshold && (bestOrd == -1 || y > bestY || (y == bestY && ord > bestOrd)) {
			bestOrd = ord
			bestY = y
		}
	}
	if bestOrd >= 0 {
		tab.ActiveHeading.Set(bestOrd)
	}
}
