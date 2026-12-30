package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

const (
	// 左侧留白低于该宽度时自动隐藏刻度条，避免贴近正文
	immersiveOutlineMinLeftGutter float32 = 58

	immersiveTickHotzoneWidth      float32 = 54
	immersiveTickLeftInset         float32 = 14
	immersiveTickStep              float32 = 12
	immersiveTickHeight            float32 = 2
	immersiveTickActiveHeight      float32 = 2.5
	immersiveTickPadY              float32 = 12
	immersiveTickMinVerticalMargin float32 = 84
	immersiveTickMaxHeightRatio    float32 = 0.34
	immersiveTickMaxHeight         float32 = 240

	immersiveLensLeftOffset     float32 = 56
	immersiveLensNeighborHeight float32 = 20
	immersiveLensFocusHeight    float32 = 24
	immersiveLensTotalHeight    float32 = immersiveLensNeighborHeight*2 + immersiveLensFocusHeight
	immersiveLensNeighborAlpha  float32 = 0.34
	immersiveLensMinWidth       float32 = 110
	immersiveLensMaxWidth       float32 = 200

	immersiveTypingDimOpacity float32 = 0.28
	immersiveTypingIdleDelay          = 1400 * time.Millisecond
)

var (
	immersiveLensFadeMotion = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	immersiveLensMoveMotion = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	immersiveTypingMotion   = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseInOut}
)

func immersiveOutlineLeftGutter(windowWidth, readerWidth float32, readingWidth int) float32 {
	wrapW := readerWrapWidth(windowWidth, readerWidth, readingWidth)
	return (readerWidth-wrapW)/2 + editorHorizontalPadding
}

func immersiveOutlineHasSpace(windowWidth, readerWidth float32, readingWidth int) bool {
	return immersiveOutlineLeftGutter(windowWidth, readerWidth, readingWidth) >= immersiveOutlineMinLeftGutter
}

func immersiveTickBaseWidth(depth int) float32 {
	switch depth {
	case 0:
		return 16
	case 1:
		return 12
	case 2:
		return 8
	default:
		return 6
	}
}

// visibleTickWindow 在标题超出视口可容纳条数时，围绕锚点或手动偏移裁剪展示窗口
func visibleTickWindow(count, activeIdx, maxTicks, manualStart int) (start, end int) {
	if count <= 0 || maxTicks <= 0 {
		return 0, 0
	}
	if count <= maxTicks {
		return 0, count
	}
	if manualStart >= 0 {
		start = max(0, min(manualStart, count-maxTicks))
		return start, start + maxTicks
	}
	center := max(0, activeIdx)
	start = center - maxTicks/2
	start = max(0, min(start, count-maxTicks))
	return start, start + maxTicks
}

func tickEdgeAlpha(offset, visibleCount int, clippedTop, clippedBottom bool) float32 {
	alpha := float32(1)
	if clippedTop {
		switch offset {
		case 0:
			alpha = min(alpha, 0.25)
		case 1:
			alpha = min(alpha, 0.55)
		}
	}
	if clippedBottom {
		switch visibleCount - 1 - offset {
		case 0:
			alpha = min(alpha, 0.25)
		case 1:
			alpha = min(alpha, 0.55)
		}
	}
	return alpha
}

func immersiveTickMaxCount(viewportHeight float32) int {
	usable := min(
		immersiveTickMaxHeight,
		viewportHeight*immersiveTickMaxHeightRatio,
		viewportHeight-2*immersiveTickMinVerticalMargin,
	)
	return max(0, int((usable-2*immersiveTickPadY)/immersiveTickStep))
}

func immersiveOutlineActiveIndex(rows []mdxmd.OutlineRow, activeOrdinal int) int {
	for i, row := range rows {
		if row.Item.Ordinal == activeOrdinal {
			return i
		}
	}
	return -1
}

// tickSlotAtY 将刻度热区内的指针 Y 坐标连续吸附到最近的可见刻度槽
func tickSlotAtY(localY float32, visibleCount int) int {
	if visibleCount <= 0 {
		return -1
	}
	slot := int(math.Floor(float64((localY - immersiveTickPadY) / immersiveTickStep)))
	return max(0, min(visibleCount-1, slot))
}

func tickSlotCenterY(slot int) float32 {
	return immersiveTickPadY + (float32(slot)+0.5)*immersiveTickStep
}

// immersiveOutlineView 在沉浸模式左侧渲染层级刻度条，悬停时以无框微光聚光仅显露当前与相邻标题
func immersiveOutlineView(
	a *app.App,
	tab *app.Tab,
	vb *viewBridge,
	readerWidth func() float32,
	immersive *ui.Animated,
	typing *ui.Signal[bool],
) {
	c := ui.Current()
	window := c.Size()

	rowsMemo := ui.NewMemoFunc(func() []mdxmd.OutlineRow {
		return mdxmd.BuildOutlineRows(tab.Outline.Get().Items)
	}, nil)

	canShow := func() bool {
		if len(rowsMemo.Get()) == 0 {
			return false
		}
		if !a.ImmersiveMode.Get() && immersive.Get() <= 0 {
			return false
		}
		return immersiveOutlineHasSpace(window.Get().Width, readerWidth(), a.Settings.Get().General.ReadingWidth)
	}

	tickHovered := ui.NewSignal(false)
	hoveredIdx := ui.NewSignal(-1)
	displayIdx := ui.NewSignal(-1) // 淡出动画期间保留最后一次聚焦索引，避免文字突然消失
	manualWindowStart := ui.NewSignal(-1)
	lensY := ui.NewAnimated(0, immersiveLensMoveMotion)

	var (
		suppressedByTyping bool
		lastPointerY       float32 = -1
		wheelRemainder     float32
	)

	currentWindow := func(rows []mdxmd.OutlineRow, height float32, activeOrd, manualStart int) (start, end int) {
		maxTicks := immersiveTickMaxCount(height)
		activeIdx := immersiveOutlineActiveIndex(rows, activeOrd)
		return visibleTickWindow(len(rows), activeIdx, maxTicks, manualStart)
	}

	focusSlot := func(slot, idx int) {
		targetY := tickSlotCenterY(slot)
		if hoveredIdx.Peek() < 0 {
			lensY.Jump(targetY)
		} else {
			lensY.Set(targetY)
		}
		hoveredIdx.Set(idx)
		displayIdx.Set(idx)
	}

	clearHover := func() {
		hoveredIdx.Set(-1)
		manualWindowStart.Set(-1)
		wheelRemainder = 0
	}

	// 1. 退出沉浸模式、留白不足或大纲清空时立即收起聚光
	ui.Watch(func() bool {
		return a.ImmersiveMode.Get() &&
			len(rowsMemo.Get()) > 0 &&
			immersiveOutlineHasSpace(window.Get().Width, readerWidth(), a.Settings.Get().General.ReadingWidth)
	}, func(usable, _ bool) {
		if !usable {
			suppressedByTyping = false
			tickHovered.Set(false)
			clearHover()
		}
	})

	// 2. 连续打字时安静收起聚光，防止指针留在左侧持续显示文字
	ui.Watch(typing.Get, func(isTyping, _ bool) {
		if isTyping && hoveredIdx.Peek() >= 0 {
			suppressedByTyping = true
			clearHover()
		}
	})

	// 3. 大纲条目数缩小导致悬停索引越界时安全收敛
	ui.Watch(func() int { return len(rowsMemo.Get()) }, func(n, _ int) {
		if hoveredIdx.Peek() >= n {
			clearHover()
		}
		if displayIdx.Peek() >= n {
			displayIdx.Set(-1)
		}
	})

	lensReveal := ui.AnimateTo(func() float32 {
		if hoveredIdx.Get() >= 0 {
			return 1
		}
		return 0
	}, immersiveLensFadeMotion)

	typingOpacity := ui.AnimateTo(func() float32 {
		if typing.Get() && hoveredIdx.Get() < 0 && !tickHovered.Get() {
			return immersiveTypingDimOpacity
		}
		return 1
	}, immersiveTypingMotion)

	lensMaxWidth := func() float32 {
		gutter := immersiveOutlineLeftGutter(window.Get().Width, readerWidth(), a.Settings.Get().General.ReadingWidth)
		return min(immersiveLensMaxWidth, max(immersiveLensMinWidth, gutter+24))
	}

	ui.Show(canShow, func() {
		tickVisible := func() bool {
			return immersiveTickMaxCount(window.Get().Height) > 0
		}
		ui.Show(tickVisible, func() {
			trackHeight := func() float32 {
				rows := rowsMemo.Get()
				maxTicks := immersiveTickMaxCount(window.Get().Height)
				visible := min(len(rows), maxTicks)
				return float32(visible)*immersiveTickStep + 2*immersiveTickPadY
			}
			tickAlpha := func() float32 {
				return immersive.Get() * typingOpacity.Get()
			}
			tickInactive := func() bool {
				return !a.ImmersiveMode.Get()
			}

			ui.Box().PassThrough(true).Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Bottom(0),
				s.Left(0),
				s.ZIndex(2),
				s.Justify(s.Center),
				s.Align(s.Start),
			).Children(func() {
				// 刻度与局部聚光的共同垂直居中锚点，允许聚光文字向留白自由延展不裁切
				ui.Box().PassThrough(true).Style(
					s.Width(immersiveTickHotzoneWidth),
					s.Height(trackHeight),
					s.Overflow(s.Visible),
					s.Pose(func() s.Transform {
						return s.Transform{X: -(1 - immersive.Get()) * 8}
					}),
				).Children(func() {
					tickEl := ui.Box().
						Label(l10n.T("目录")).
						IgnoreInput(tickInactive).
						AccessHidden(tickInactive).
						Style(
							s.Width(s.Fill),
							s.Height(s.Fill),
							s.Cursor(s.CursorPointer),
							s.Opacity(tickAlpha),
						).
						OnHover(func(in bool) {
							tickHovered.Set(in)
							if !in {
								suppressedByTyping = false
								lastPointerY = -1
								clearHover()
								return
							}
							if suppressedByTyping {
								return
							}
							typing.Set(false)
						}).
						OnPointerMove(func(_, y float32) {
							if !a.ImmersiveMode.Peek() {
								return
							}
							lastPointerY = y
							if suppressedByTyping {
								suppressedByTyping = false
							}
							typing.Set(false)
							rows := rowsMemo.Peek()
							start, end := currentWindow(rows, window.Peek().Height, tab.ActiveHeading.Peek(), manualWindowStart.Peek())
							slot := tickSlotAtY(y, end-start)
							if slot < 0 {
								clearHover()
								return
							}
							focusSlot(slot, start+slot)
						}).
						OnClick(func() {
							idx := hoveredIdx.Peek()
							rows := rowsMemo.Peek()
							if idx < 0 || idx >= len(rows) {
								return
							}
							vb.jumpOutline(a, rows[idx].Item.Ordinal)
						}).
						OnScroll(func(ev ui.ScrollEvent) bool {
							rows := rowsMemo.Peek()
							maxTicks := immersiveTickMaxCount(window.Peek().Height)
							if len(rows) <= maxTicks || ev.DY == 0 || ev.Mods&ui.Shift != 0 {
								return false
							}
							start, _ := currentWindow(rows, window.Peek().Height, tab.ActiveHeading.Peek(), manualWindowStart.Peek())
							wheelRemainder += ev.DY
							step := int(wheelRemainder / 24)
							if step != 0 {
								wheelRemainder -= float32(step) * 24
								nextStart := max(0, min(len(rows)-maxTicks, start+step))
								manualWindowStart.Set(nextStart)
								if lastPointerY >= 0 {
									slot := tickSlotAtY(lastPointerY, maxTicks)
									if slot >= 0 {
										focusSlot(slot, nextStart+slot)
									}
								}
							}
							return true
						}).
						Draw(func(p *ui.Painter, r ui.Rect) {
							rows := rowsMemo.Peek()
							start, end := currentWindow(rows, window.Peek().Height, tab.ActiveHeading.Peek(), manualWindowStart.Peek())
							visible := end - start
							if visible <= 0 {
								return
							}
							activeOrd := tab.ActiveHeading.Peek()
							hIdx := hoveredIdx.Peek()
							clippedTop := start > 0
							clippedBottom := end < len(rows)

							leftEdge := r.X + immersiveTickLeftInset
							topY := r.Y + (r.H-float32(visible)*immersiveTickStep)/2

							for i := start; i < end; i++ {
								row := rows[i]
								active := row.Item.Ordinal == activeOrd
								hovered := i == hIdx
								neighbor := hIdx >= 0 && (i == hIdx-1 || i == hIdx+1)

								w := immersiveTickBaseWidth(row.Depth)
								h := immersiveTickHeight
								col := appPalette.OutlineTick
								switch {
								case hovered:
									w += 16
									h = immersiveTickActiveHeight
									col = appPalette.TextPrimary
								case active:
									w += 10
									h = immersiveTickActiveHeight
									col = appPalette.TextPrimary
								case neighbor:
									w += 5
									col = appPalette.TextSecondary.Alpha(0.45)
								}
								if !hovered && !active {
									if edge := tickEdgeAlpha(i-start, visible, clippedTop, clippedBottom); edge < 1 {
										col = col.Alpha(edge)
									}
								}

								slotTop := topY + float32(i-start)*immersiveTickStep
								rect := ui.Rect{
									X: leftEdge,
									Y: slotTop + (immersiveTickStep-h)/2,
									W: w,
									H: h,
								}
								p.Fill(rect, col, h/2)

								// 预览其他章节时，在当前所在章节刻度左侧点亮极小圆点以保留位置锚定
								if active && hIdx >= 0 && !hovered {
									const dotSize float32 = 2.5
									dot := ui.Rect{
										X: leftEdge - 6,
										Y: slotTop + (immersiveTickStep-dotSize)/2,
										W: dotSize,
										H: dotSize,
									}
									p.Fill(dot, appPalette.TextPrimary.Alpha(0.7), dotSize/2)
								}
							}
						})

					ui.Effect(func() {
						_ = rowsMemo.Get()
						_ = window.Get()
						_ = tab.ActiveHeading.Get()
						_ = hoveredIdx.Get()
						_ = manualWindowStart.Get()
						tickEl.Repaint()
					})

					// 右侧无框微光聚光文字：仅显示当前聚焦行与紧邻上下各一条淡影
					ui.Show(func() bool {
						return (hoveredIdx.Get() >= 0 || lensReveal.Get() > 0) && displayIdx.Get() >= 0
					}, func() {
						ui.Column().
							IgnoreInput(true).
							AccessHidden(func() bool { return hoveredIdx.Get() < 0 }).
							Style(
								s.Position(s.Absolute),
								s.Left(immersiveLensLeftOffset),
								s.Top(0),
								s.Width(lensMaxWidth),
								s.Height(immersiveLensTotalHeight),
								s.Align(s.Start),
								s.Opacity(func() float32 { return lensReveal.Get() * immersive.Get() }),
								s.Pose(func() s.Transform {
									reveal := lensReveal.Get()
									return s.Transform{
										X: -(1 - reveal) * 5,
										Y: lensY.Get() - immersiveLensTotalHeight/2,
									}
								}),
							).
							Children(func() {
								immersiveLensRow(rowsMemo.Get, displayIdx.Get, -1, lensMaxWidth)
								immersiveLensRow(rowsMemo.Get, displayIdx.Get, 0, lensMaxWidth)
								immersiveLensRow(rowsMemo.Get, displayIdx.Get, 1, lensMaxWidth)
							})
					})
				})
			})
		})
	})
}

func immersiveLensRow(
	rows func() []mdxmd.OutlineRow,
	centerIdx func() int,
	offset int,
	maxWidth func() float32,
) {
	isFocus := offset == 0
	rowH := immersiveLensNeighborHeight
	if isFocus {
		rowH = immersiveLensFocusHeight
	}
	text := func() string {
		list := rows()
		idx := centerIdx() + offset
		if idx < 0 || idx >= len(list) {
			return ""
		}
		return list[idx].Item.Text
	}
	ui.Row().Style(
		s.Height(rowH),
		s.Align(s.Center),
	).Children(func() {
		ui.Show(func() bool { return text() != "" }, func() {
			textColor := appPalette.TextSecondary.Alpha(immersiveLensNeighborAlpha)
			fontSize := float32(12)
			weight := s.Weight(400)
			if isFocus {
				textColor = appPalette.TextPrimary
				fontSize = 13
				weight = s.Weight(500)
			}
			// 仅用同画布底色极轻柔地垫在文字下方，视觉上无框融入且窄屏不与正文重影
			ui.Box().Style(
				s.Padding(2, 6),
				s.Radius(6),
				s.MaxWidth(maxWidth),
				s.Background(appPalette.EditorBg.Alpha(0.92)),
			).Children(func() {
				ui.Text(text).Style(
					s.FontSize(fontSize),
					s.FontWeight(weight),
					s.TextColor(textColor),
					s.SingleLine(true),
					s.Ellipsis("..."),
				)
			})
		})
	})
}
