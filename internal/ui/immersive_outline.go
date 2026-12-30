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
	immersiveOutlineMinLeftGutter float32 = 64

	immersiveTickHotzoneWidth      float32 = 60
	immersiveTickLeftInset         float32 = 14
	immersiveTickStep              float32 = 12
	immersiveTickHeight            float32 = 2
	immersiveTickActiveHeight      float32 = 2.5
	immersiveTickPadY              float32 = 12
	immersiveTickMinVerticalMargin float32 = 84
	immersiveTickMaxHeightRatio    float32 = 0.34
	immersiveTickMaxHeight         float32 = 240

	immersiveWaveSigma      float64 = 0.68 // 锐化波峰，拉开当前选中与相邻刻度的长度区分度
	immersiveWaveMaxExtra   float32 = 22
	immersiveWaveRiseRate   float64 = 34 // 指尖逼近时快速贴手
	immersiveWaveFallRate   float64 = 10 // 指尖离开时柔顺阻尼回落
	immersiveReelFollowRate float64 = 24 // 卷轴连续追随指针阻尼

	immersiveLensLeftOffset float32 = 62
	immersiveReelRowHeight  float32 = 24
	immersiveReelHeight     float32 = 76
	immersiveLensMinWidth   float32 = 110
	immersiveLensMaxWidth   float32 = 200

	immersiveTypingDimOpacity float32 = 0.28
	immersiveTypingIdleDelay          = 1400 * time.Millisecond
)

var (
	immersiveLensFadeMotion = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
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

func tickFloatSlotAtY(localY float32, visibleCount int) float32 {
	if visibleCount <= 0 {
		return 0
	}
	f := (localY-immersiveTickPadY)/immersiveTickStep - 0.5
	return max(0, min(float32(visibleCount-1), f))
}

func tickSlotCenterY(slot int) float32 {
	return immersiveTickPadY + (float32(slot)+0.5)*immersiveTickStep
}

// tickWaveEnergy 按刻度到连续指针的高斯距离计算波形强度 [0, 1]
func tickWaveEnergy(slot int, pointerY float32) float32 {
	d := float64(tickSlotCenterY(slot)-pointerY) / float64(immersiveTickStep)
	v := math.Exp(-(d * d) / (2 * immersiveWaveSigma * immersiveWaveSigma))
	if v < 0.015 {
		return 0
	}
	return float32(v)
}

func lerpByte(a, b uint8, t float32) uint8 {
	return uint8(math.Round(float64(a) + (float64(b)-float64(a))*float64(t)))
}

func tickInterpolatedColor(t float32) s.Color {
	t = max(0, min(1, t))
	// 浅色 #C6C6CC -> #2C2C31，深色 #484850 -> #F5F5F7
	light := s.RGBA(
		lerpByte(0xC6, 0x2C, t),
		lerpByte(0xC6, 0x2C, t),
		lerpByte(0xCC, 0x31, t),
		1,
	)
	dark := s.RGBA(
		lerpByte(0x48, 0xF5, t),
		lerpByte(0x48, 0xF5, t),
		lerpByte(0x50, 0xF7, t),
		1,
	)
	return s.LightDark(light, dark)
}

type reelState struct {
	center int
	frac   float32
	anchor float32
}

// immersiveOutlineView 在沉浸模式左侧渲染连续距离场 + 轻阻尼刻度，悬停时以羽化微卷轴连续展示邻近标题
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
	manualWindowStart := ui.NewSignal(-1)
	reel := ui.NewSignal(reelState{center: -1})

	var (
		suppressedByTyping bool
		hoverActive        bool
		pointerY           float32 = -1
		wheelRemainder     float32

		energies        []float32 // 每条可见刻度独立的阻尼能量
		smoothFloatSlot float32
		smoothAnchorY   float32
		reelInitialized bool
		lastFrameAt     time.Time
		repaintTicks    func()
	)

	currentWindow := func(rows []mdxmd.OutlineRow, height float32, activeOrd, manualStart int) (start, end int) {
		maxTicks := immersiveTickMaxCount(height)
		activeIdx := immersiveOutlineActiveIndex(rows, activeOrd)
		return visibleTickWindow(len(rows), activeIdx, maxTicks, manualStart)
	}

	syncReelSignal := func(start int, floatSlot, anchor float32) {
		relCenter := int(math.Round(float64(floatSlot)))
		reel.Set(reelState{
			center: start + relCenter,
			frac:   floatSlot - float32(relCenter),
			anchor: anchor,
		})
	}

	var motionLoop *ui.FrameLoop
	motionLoop = ui.OnFrame(func(f ui.Frame) bool {
		rows := rowsMemo.Peek()
		start, end := currentWindow(rows, window.Peek().Height, tab.ActiveHeading.Peek(), manualWindowStart.Peek())
		visible := end - start
		if visible <= 0 {
			energies = energies[:0]
			return false
		}
		if len(energies) != visible {
			next := make([]float32, visible)
			copy(next, energies)
			energies = next
		}

		dt := 1.0 / 60.0
		if !lastFrameAt.IsZero() {
			if d := f.Now.Sub(lastFrameAt).Seconds(); d > 0 && d < 0.1 {
				dt = d
			}
		}
		lastFrameAt = f.Now

		reduceMotion := c.Preferences().ReduceMotion
		riseAlpha := float32(1 - math.Exp(-immersiveWaveRiseRate*dt))
		fallAlpha := float32(1 - math.Exp(-immersiveWaveFallRate*dt))
		reelAlpha := float32(1 - math.Exp(-immersiveReelFollowRate*dt))

		stillMoving := false
		for slot := range visible {
			var target float32
			if hoverActive && pointerY >= 0 {
				target = tickWaveEnergy(slot, pointerY)
			}
			cur := energies[slot]
			if reduceMotion {
				cur = target
			} else if target > cur {
				cur += (target - cur) * riseAlpha
			} else {
				cur += (target - cur) * fallAlpha
			}
			if math.Abs(float64(cur-target)) < 0.004 {
				cur = target
			} else {
				stillMoving = true
			}
			energies[slot] = cur
		}

		if hoverActive && pointerY >= 0 {
			targetSlot := tickFloatSlotAtY(pointerY, visible)
			targetAnchor := max(tickSlotCenterY(0), min(tickSlotCenterY(visible-1), pointerY))
			if reduceMotion || !reelInitialized {
				smoothFloatSlot = targetSlot
				smoothAnchorY = targetAnchor
				reelInitialized = true
			} else {
				smoothFloatSlot += (targetSlot - smoothFloatSlot) * reelAlpha
				smoothAnchorY += (targetAnchor - smoothAnchorY) * reelAlpha
				if math.Abs(float64(smoothFloatSlot-targetSlot)) >= 0.003 || math.Abs(float64(smoothAnchorY-targetAnchor)) >= 0.2 {
					stillMoving = true
				} else {
					smoothFloatSlot = targetSlot
					smoothAnchorY = targetAnchor
				}
			}
			syncReelSignal(start, smoothFloatSlot, smoothAnchorY)
		}

		if repaintTicks != nil {
			repaintTicks()
		}
		if !stillMoving {
			lastFrameAt = time.Time{}
		}
		return stillMoving
	})
	motionLoop.Stop()
	ui.OnCleanup(motionLoop.Stop)

	startMotion := func() {
		lastFrameAt = time.Time{}
		motionLoop.Start()
	}

	clearHover := func() {
		hoverActive = false
		hoveredIdx.Set(-1)
		manualWindowStart.Set(-1)
		wheelRemainder = 0
		reelInitialized = false
		startMotion()
	}

	applyPointer := func(y float32, snap bool) {
		rows := rowsMemo.Peek()
		start, end := currentWindow(rows, window.Peek().Height, tab.ActiveHeading.Peek(), manualWindowStart.Peek())
		visible := end - start
		if visible <= 0 {
			clearHover()
			return
		}
		pointerY = y
		hoverActive = true
		slot := tickSlotAtY(y, visible)
		hoveredIdx.Set(start + slot)

		if snap || !reelInitialized || c.Preferences().ReduceMotion {
			smoothFloatSlot = tickFloatSlotAtY(y, visible)
			smoothAnchorY = max(tickSlotCenterY(0), min(tickSlotCenterY(visible-1), y))
			reelInitialized = true
			syncReelSignal(start, smoothFloatSlot, smoothAnchorY)
		}
		if c.Preferences().ReduceMotion {
			if len(energies) != visible {
				energies = make([]float32, visible)
			}
			for i := range visible {
				energies[i] = tickWaveEnergy(i, y)
			}
			if repaintTicks != nil {
				repaintTicks()
			}
			return
		}
		startMotion()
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
			pointerY = -1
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

	// 3. 大纲条目数缩小导致索引越界时安全收敛
	ui.Watch(func() int { return len(rowsMemo.Get()) }, func(n, _ int) {
		if hoveredIdx.Peek() >= n {
			clearHover()
		}
		if reel.Peek().center >= n {
			reel.Set(reelState{center: -1})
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
		return min(immersiveLensMaxWidth, max(immersiveLensMinWidth, gutter-immersiveLensLeftOffset-8))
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
								pointerY = -1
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
							if suppressedByTyping {
								suppressedByTyping = false
							}
							typing.Set(false)
							applyPointer(y, !hoverActive)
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
								if pointerY >= 0 {
									applyPointer(pointerY, false)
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
							clippedTop := start > 0
							clippedBottom := end < len(rows)

							leftEdge := r.X + immersiveTickLeftInset
							topY := r.Y + (r.H-float32(visible)*immersiveTickStep)/2

							for slot := range visible {
								i := start + slot
								row := rows[i]
								active := row.Item.Ordinal == activeOrd

								var energy float32
								if slot < len(energies) {
									energy = energies[slot]
								}
								extra := energy * immersiveWaveMaxExtra
								colorMix := energy
								heightMix := energy
								if active {
									extra = max(extra, 10)
									colorMix = 1
									heightMix = 1
								}

								w := immersiveTickBaseWidth(row.Depth) + extra
								h := immersiveTickHeight + (immersiveTickActiveHeight-immersiveTickHeight)*heightMix
								col := tickInterpolatedColor(colorMix)
								if !active && energy < 0.7 {
									if edge := tickEdgeAlpha(slot, visible, clippedTop, clippedBottom); edge < 1 {
										col = col.Alpha(edge + (1-edge)*energy)
									}
								}

								slotTop := topY + float32(slot)*immersiveTickStep
								rect := ui.Rect{
									X: leftEdge,
									Y: slotTop + (immersiveTickStep-h)/2,
									W: w,
									H: h,
								}
								p.Fill(rect, col, h/2)

								// 预览其他章节时，在当前所在章节刻度左侧柔和浮现微点锚定位置
								if active && hoverActive && energy < 0.75 {
									const dotSize float32 = 2.5
									dotAlpha := float32(0.75) * (1 - energy)
									dot := ui.Rect{
										X: leftEdge - 6,
										Y: slotTop + (immersiveTickStep-dotSize)/2,
										W: dotSize,
										H: dotSize,
									}
									p.Fill(dot, appPalette.TextPrimary.Alpha(dotAlpha), dotSize/2)
								}
							}
						})

					repaintTicks = tickEl.Repaint
					ui.OnCleanup(func() { repaintTicks = nil })

					ui.Effect(func() {
						_ = rowsMemo.Get()
						_ = window.Get()
						_ = tab.ActiveHeading.Get()
						_ = hoveredIdx.Get()
						_ = manualWindowStart.Get()
						tickEl.Repaint()
					})

					// 方案 3B：连续亚像素微卷轴视口（靠逐行连续淡隐实现边缘羽化，避免纯色矩形遮罩侵扰正文）
					ui.Show(func() bool {
						return (hoveredIdx.Get() >= 0 || lensReveal.Get() > 0) && reel.Get().center >= 0
					}, func() {
						ui.Box().
							IgnoreInput(true).
							AccessHidden(func() bool { return hoveredIdx.Get() < 0 }).
							Style(
								s.Position(s.Absolute),
								s.Left(immersiveLensLeftOffset),
								s.Top(0),
								s.Width(lensMaxWidth),
								s.Height(immersiveReelHeight),
								s.Overflow(s.Clip),
								s.Opacity(func() float32 { return lensReveal.Get() * immersive.Get() }),
								s.Pose(func() s.Transform {
									reveal := lensReveal.Get()
									return s.Transform{
										X: -(1 - reveal) * 5,
										Y: reel.Get().anchor - immersiveReelHeight/2,
									}
								}),
							).
							Children(func() {
								// 围绕中心渲染 5 行，使任意亚像素滚动都填满裁切视口且零跳变
								for _, offset := range []int{-2, -1, 0, 1, 2} {
									immersiveReelRow(rowsMemo.Get, reel.Get, offset, lensMaxWidth)
								}
							})
					})
				})
			})
		})
	})
}

func immersiveReelRow(
	rows func() []mdxmd.OutlineRow,
	state func() reelState,
	offset int,
	maxWidth func() float32,
) {
	text := func() string {
		list := rows()
		idx := state().center + offset
		if idx < 0 || idx >= len(list) {
			return ""
		}
		return list[idx].Item.Text
	}
	dist := func() float32 {
		return float32(math.Abs(float64(float32(offset) - state().frac)))
	}
	ui.Show(func() bool { return text() != "" }, func() {
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Top(0),
			s.Height(immersiveReelRowHeight),
			s.Align(s.Center),
			s.Pose(func() s.Transform {
				y := (immersiveReelHeight-immersiveReelRowHeight)/2 + (float32(offset)-state().frac)*immersiveReelRowHeight
				return s.Transform{Y: y}
			}),
		).Children(func() {
			ui.Box().Style(
				s.Padding(2, 6),
				s.Radius(6),
				s.MaxWidth(maxWidth),
				s.Background(appPalette.EditorBg.Alpha(0.94)),
			).Children(func() {
				ui.Text(text).Style(s.Dynamic(func() s.Attr {
					d := dist()
					focus := float32(math.Exp(-float64(d*d) / (2 * 0.78 * 0.78)))
					edgeFade := max(0, min(1, (1.65-d)/0.55))
					alpha := (0.16 + 0.84*focus) * edgeFade
					w := s.Weight(400)
					if d < 0.45 {
						w = s.Weight(500)
					}
					return s.Of(
						s.FontSize(12.2+0.8*focus),
						s.FontWeight(w),
						s.TextColor(appPalette.TextPrimary.Alpha(alpha)),
						s.SingleLine(true),
						s.Ellipsis("..."),
					)
				}))
			})
		})
	})
}
