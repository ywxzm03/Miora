package ui

import (
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
)

const (
	headerGap          = 8
	headerControlGap   = 6
	headerControlWidth = 3*iconButtonSize + 2*headerControlGap
	tabCapsuleMaxShare = 0.78
	tabPaddingLeft     = 10
	tabPaddingRight    = 8
	tabItemGap         = 6
	tabIconWidth       = 16
	tabCloseWidth      = 18
	tabChromeWidth     = tabPaddingLeft + tabPaddingRight + 2*tabItemGap + tabIconWidth + tabCloseWidth
)

var tabTitleStyle = s.Of(s.FontSize(interfaceFontSize), s.FontWeight(s.Weight(500)))

func rightHeaderView(
	a *app.App,
	sidebarReveal *ui.Animated,
	sidebarWidth func() float32,
	controlsHovered func() bool,
	immersive *ui.Animated,
) {
	c := ui.Current()
	bar, window := c.TitleBar(), c.Size()
	leftPadding := func() float32 {
		pad := 12 + 4*sidebarReveal.Get()
		if left := bar.Get().Left; left > 0 {
			pad = max(pad, left+14-sidebarWidth())
		}
		return pad
	}
	rightPadding := func() float32 { return max(bar.Get().Right, 8) + 8 }
	tabWidth := func() float32 {
		width := window.Get().Width
		available := width - sidebarWidth() - leftPadding() - rightPadding() - headerGap - headerControlWidth
		return min(width*tabCapsuleMaxShare, available)
	}

	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		reveal := sidebarReveal.Get()
		inset := windowDragInset(b) * reveal
		rowHeight := readerHeaderHeight(b)
		normalHeight := rowHeight + inset + (max(rowHeight, b.Height, b.Bottom)-rowHeight)*(1-reveal)
		return s.Of(
			s.Width(s.Fill),
			s.Height(normalHeight*(1-immersive.Get())),
			s.Padding(inset*(1-immersive.Get()), rightPadding(), 0, leftPadding()),
			s.Align(s.Center),
			s.NoShrink(true),
			s.Background(appPalette.EditorBg),
			s.Overflow(s.Clip),
		)
	})).Children(func() {
		ui.Show(func() bool { return !a.ImmersiveMode.Get() }, func() {
			rightHeaderControls(a, controlsHovered, tabWidth)
		})
	})
}

func immersiveExitControl(a *app.App, controlsHovered func() bool) {
	bar := ui.Current().TitleBar()
	ui.Show(func() bool { return a.ImmersiveMode.Get() && controlsHovered() }, func() {
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Right(func() float32 { return max(bar.Get().Right, 8) + 8 }),
			s.Top(0),
			s.Height(func() float32 { return topBarHeight(bar.Get()) }),
			s.Gap(headerControlGap),
			s.Align(s.Center),
			s.ZIndex(2),
			hoverRevealMotion,
		).Children(func() {
			typewriterToggleButton(a)
			immersiveToggleButton(a, true)
		})
	})
}

// immersiveDragRegion 在沉浸模式隐藏标题栏后保留窗口顶部的拖拽区域
func immersiveDragRegion(pointerInReader *ui.Signal[bool], pointer *ui.Signal[ui.Point]) {
	bar := ui.Current().TitleBar()
	var handle ui.Element
	handle = ui.Box().DragWindow().Style(
		s.Position(s.Absolute),
		s.Left(0),
		s.Right(func() float32 {
			return max(bar.Get().Right, 8) + 8 + 2*iconButtonSize + headerControlGap + 8
		}),
		s.Top(0),
		s.Height(readerHeaderMinHeight),
		s.ZIndex(1),
	).OnPointerMove(func(x, y float32) {
		pointerInReader.Set(true)
		wx, wy := handle.LocalToWindow(x, y)
		pointer.Set(ui.Point{X: wx, Y: wy})
	})
}

var headerControlsMotion = s.Of(
	ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: workspaceMotion}),
	s.Enter(s.Translate(0, -8), s.Opacity(0)),
	s.Exit(s.Translate(0, -8), s.Opacity(0)),
)

func rightHeaderControls(a *app.App, controlsHovered func() bool, tabWidth func() float32) {
	isActive := ui.NewSelector(a.ActiveTabID)
	hoveredTab := ui.NewSignal("")
	// 仅在标签顺序改变时更新相邻关系。
	previousTab := ui.NewMemoFunc(func() map[string]string {
		tabs := a.Tabs.Get()
		prev := make(map[string]string, len(tabs))
		for i := 1; i < len(tabs); i++ {
			prev[tabs[i].ID] = tabs[i-1].ID
		}
		return prev
	}, nil)
	scroll := ui.NewScrollState()
	drag := newTabDragController(a, scroll)
	var wheelGoalX float32
	ui.OnCleanup(drag.stopEdgeScroll)

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(headerGap), s.Align(s.Center), headerControlsMotion).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).DrawOver(func(p *ui.Painter, r ui.Rect) {
			if len(a.Tabs.Peek()) <= 1 || p.Preferences().ReduceTransparency {
				return
			}
			const fadeW float32 = 16
			if r.W <= fadeW*2 {
				return
			}
			scrollX, maxX := scroll.X(), scroll.MaxX()
			if scrollX > 1 {
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fadeW, H: r.H}, ui.LinearGradient{
					From: appPalette.EditorBg, To: appPalette.EditorBg.Alpha(0), Angle: 90,
				}, 0)
			}
			if maxX > 1 && scrollX < maxX-1 {
				p.FillGradient(ui.Rect{X: r.X + r.W - fadeW, Y: r.Y, W: fadeW, H: r.H}, ui.LinearGradient{
					From: appPalette.EditorBg.Alpha(0), To: appPalette.EditorBg, Angle: 90,
				}, 0)
			}
		}).Children(func() {
			ui.Row().Ref(&drag.stripEl).Role(ui.RoleTabList).Scrollbars(false).TrackScroll(scroll).OnScroll(func(ev ui.ScrollEvent) bool {
				// 拖拽排序期间锁住滚轮，避免误滚打断手势
				if drag.isDragging() {
					return true
				}
				// 触控板双指横向滑动交给原生 ScrollX 处理，保留系统惯性
				if ev.DX != 0 {
					return false
				}
				// 鼠标纯垂直滚轮自动转为标签条横向平滑滚动
				if ev.DY == 0 || scroll.MaxX() <= 0 {
					return false
				}
				baseX := scroll.X()
				if scroll.Scrolling() {
					baseX = wheelGoalX
				}
				target := min(scroll.MaxX(), max(0, baseX+ev.DY))
				wheelGoalX = target
				if target == scroll.X() {
					return true
				}
				if ev.Precise {
					scroll.ScrollTo(target, 0)
				} else {
					scroll.ScrollTo(target, 0, tabWheelScrollMotion)
				}
				return true
			}).Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Gap(tabListGap),
				s.Align(s.Center),
				s.Overflow(s.ScrollX),
			).Children(func() {
				ui.For(a.Tabs, func(tab *app.Tab) string { return tab.ID }, func(tab *app.Tab) {
					tabItemView(a, tab, isActive, tabWidth, drag, hoveredTab, func() string { return previousTab.Get()[tab.ID] })
				})
				ui.Box().DragWindow().Style(s.Grow(1), s.MinWidth(24), s.Height(s.Fill))
			})
		})

		// 预留控件宽度，避免悬停时标签栏位移
		ui.Show(func() bool { return a.ActiveTabID.Get() != "" }, func() {
			ui.Row().Style(s.Width(headerControlWidth), s.Gap(headerControlGap), s.Align(s.Center), s.NoShrink(true)).
				Children(func() {
					ui.Show(controlsHovered, func() {
						ui.Row().Style(s.Gap(headerControlGap), s.Align(s.Center), hoverRevealMotion).Children(func() {
							ui.Box().Label(l10n.T("切换侧边栏")).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(func() {
								a.ToggleSidebarOpen()
							}).Children(func() {
								ui.Icon(icons.SidebarToggle).Style(s.Width(16), s.Height(16))
							})

							typewriterToggleButton(a)
							immersiveToggleButton(a, false)
						})
					})
				})
		})
	})
}

func typewriterToggleButton(a *app.App) {
	ui.Box().Label(l10n.T("切换打字机模式")).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(a.ToggleTypewriterMode).Children(func() {
		ui.DynamicOn(a.TypewriterMode.Get, func(on bool) {
			if on {
				ui.Icon(icons.TypewriterOn).Style(s.Width(16), s.Height(16))
				return
			}
			ui.Icon(icons.TypewriterOff).Style(s.Width(16), s.Height(16))
		})
	})
}

func immersiveToggleButton(a *app.App, exit bool) {
	icon := icons.ImmersiveEnter
	if exit {
		icon = icons.ImmersiveExit
	}
	ui.Box().Label(l10n.T("切换沉浸模式")).Role(ui.RoleButton).Style(iconButtonStyle()).OnClick(a.ToggleImmersiveMode).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
	})
}

func tabItemView(a *app.App, tab *app.Tab, isActive *ui.Selector[string], tabWidth func() float32, drag *tabDragController, hoveredTab *ui.Signal[string], previousTab func() string) {
	c := ui.Current()
	hovered := ui.NewSignal(false)
	closeHovered := ui.NewSignal(false)
	dragX := ui.NewAnimated(0, tabDragReleaseSpring)
	item := &tabDragItem{dragX: dragX}
	var closeEl ui.Element

	ui.Watch(dragX.Settled, func(settled, _ bool) {
		if settled {
			drag.onSettled(tab.ID)
		}
	})
	ui.OnCleanup(func() {
		drag.unregister(tab.ID, item)
	})

	displayTitle := ui.NewMemo(func() string {
		return fitTabTitle(c, tab.Title, max(1, tabWidth()-tabChromeWidth))
	})
	ui.Row().Ref(&item.el).Role(ui.RoleTab).Label(l10n.F("标签 %s", tab.Title)).Style(
		ui.LivePose(ui.AnimatedPose{X: dragX}),
		s.Dynamic(func() s.Attr {
			dragging := drag.isDraggingID(tab.ID)
			elevated := drag.isElevatedID(tab.ID)
			base := s.Of(
				s.Height(28),
				s.Padding(0, tabPaddingRight, 0, tabPaddingLeft),
				s.Gap(tabItemGap),
				s.Align(s.Center),
				s.Radius(appPalette.RowRadius),
				s.BorderWidth(1),
				s.BorderStyle(s.Solid),
				s.BorderColor(s.Transparent),
				s.NoShrink(true),
				s.Cursor(s.CursorPointer),
			)
			if dragging {
				return s.Of(
					base,
					s.Background(tabDragBg),
					s.BorderColor(appPalette.PopoverBorder),
					s.TextColor(appPalette.TextPrimary),
					s.Cursor(s.CursorGrabbing),
					s.ZIndex(tabDragActiveZIndex),
					tabDragElevation,
					ui.Animate(tabDragStyleTransition),
				)
			}
			styled := selectablePillStyle(isActive.Is(tab.ID), base)
			if isActive.Is(tab.ID) {
				styled = s.Of(styled, s.Background(ld("#F0F0F3", "#303134")))
			}
			if elevated {
				return s.Of(styled, s.ZIndex(tabDragSettlingZIndex), ui.Animate(tabDragStyleTransition))
			}
			return s.Of(styled, ui.Animate(tabSlideSpring))
		}),
	).OnHover(func(on bool) {
		hovered.Set(on)
		if on {
			hoveredTab.Set(tab.ID)
		} else if hoveredTab.Peek() == tab.ID {
			hoveredTab.Set("")
		}
	}).OnPointer(func(ev ui.PointerEvent) {
		drag.handlePointer(tab.ID, &closeEl, ev)
	}).PopoverMenu(func(m *ui.Menu) {
		stylePopoverMenu(m)
		if !a.IsNotePath(tab.Path) {
			m.Item(l10n.T("导入到笔记")).OnClick(func() { a.ImportPath(tab.Path) })
			m.Separator()
		}
		m.Item(l10n.T("关闭标签页")).OnClick(func() { a.RequestCloseTab(tab.ID) })
	}).OnClick(func() {
		if drag.consumeSuppressedClick(tab.ID) {
			return
		}
		a.SelectTab(tab.ID)
	}).Children(func() {
		drag.register(tab.ID, item)
		ui.Show(func() bool {
			prev := previousTab()
			active, over := a.ActiveTabID.Get(), hoveredTab.Get()
			return prev != "" && prev != active && tab.ID != active &&
				prev != over && tab.ID != over && drag.draggingID.Get() == ""
		}, func() {
			ui.Box().IgnoreInput(true).Style(
				s.Position(s.Absolute), s.Left(-3), s.Top(6), s.Height(14), s.Width(1),
				s.Background(ld("#DDDDE3", "#48484C")),
			)
		})
		ui.Box().Style(
			s.Width(tabIconWidth),
			s.Height(16),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Icon(icons.Doc).Style(s.Width(15), s.Height(15), s.TextColor(quietDocumentColor))
		})

		// 固定宽度占位，避免激活加粗后标签变宽
		ui.Box().Style(s.NoShrink(true)).Children(func() {
			ui.Text(displayTitle.Get).Style(
				tabTitleStyle,
				s.NoWrap(true),
				s.Opacity(0),
			)
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Left(0),
				s.Align(s.Center),
			).Children(func() {
				ui.Text(displayTitle.Get).Style(s.Dynamic(func() s.Attr {
					w := s.Weight(400)
					if isActive.Is(tab.ID) {
						w = s.Weight(500)
					}
					return s.Of(
						s.FontSize(interfaceFontSize),
						s.FontWeight(w),
						s.NoWrap(true),
					)
				}))
			})
		})

		ui.Box().Ref(&closeEl).Label(l10n.F("关闭 %s", tab.Title)).Role(ui.RoleButton).Style(
			s.Width(tabCloseWidth),
			s.Height(18),
			s.Radius(5),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.TextColor(appPalette.TextMuted),
			s.Hover(s.Background(appPalette.BorderSubtle), s.TextColor(appPalette.TextPrimary)),
			s.Pressed(s.Background(appPalette.PressedBg), s.Scale(0.92)),
		).OnHover(closeHovered.Set).OnClick(func() {
			a.RequestCloseTab(tab.ID)
		}).Children(func() {
			showCloseIcon := func() bool {
				return hovered.Get() || closeHovered.Get()
			}
			ui.Show(func() bool { return tab.Dirty.Get() && !showCloseIcon() }, func() {
				ui.Box().PassThrough(true).Style(
					s.Position(s.Absolute), s.Left(0), s.Top(2), s.Width(tabCloseWidth),
					s.Height(18), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("*").Style(s.Font("system-ui"), s.FontSize(14), s.FontWeight(s.Weight(500)), s.TextColor(appPalette.TextMuted))
				})
			})
			ui.Icon(icons.Close).Style(
				s.Width(11),
				s.Height(11),
				ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}}),
				s.Opacity(func() float32 {
					if showCloseIcon() {
						return 1
					}
					return 0
				}),
			)
		})
	})
}

// fitTabTitle 按加粗后的字宽省略标题，保留末尾三个字形和扩展名
func fitTabTitle(c *ui.Context, title string, width float32) string {
	full := c.ShapeText(title, tabTitleStyle, 0)
	if full.Width <= width && len(full.Lines) == 1 {
		return title
	}
	ext := filepath.Ext(title)
	stemEnd := len([]rune(strings.TrimSuffix(title, ext)))
	suffix := stemEnd
	for range 3 {
		suffix = full.PreviousBoundary(suffix)
	}
	mark := "..." + string(full.Runes[suffix:])
	cut := c.ShapeText(title, s.Of(tabTitleStyle, s.SingleLine(true), s.Ellipsis(mark)), width)
	return string(full.Runes[:min(cut.Lines[0].End, suffix)]) + mark
}
