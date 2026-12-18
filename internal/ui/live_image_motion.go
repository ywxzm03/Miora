package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

var imageDeleteMotion = ui.Animation{
	Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0},
}

type liveImageMotion struct {
	blockStart int
	firstSrc   string
	align      mdxmd.ImageAlign
	offsets    []float32
	progress   *ui.Animated
	zoom       liveImageZoomMotion
	del        liveImageDeleteMotion
}

type liveImageDeleteMotion struct {
	progress      *ui.Animated
	refresh       func()
	notifyState   func()
	pending       bool
	active        bool
	version       uint64
	line          int
	prevLine      int
	prevOldHeight float32
	prevNewHeight float32
	lineNewHeight float32
	oldSpan       float32
	width         float32
	quoteInset    float32
	align         mdxmd.ImageAlign
	item          mdxmd.ImageItem
	result        imageLoadResult
	styles        []editor.LineStyle
	motionStyles  []editor.LineStyle
}

type liveImageZoomMotion struct {
	blockStart int
	index      int
	src        string
	scale      *ui.Animated
}

type liveImageStyles struct {
	wrapper []s.Attr
	image   []s.Attr
}

func (l *liveReader) mountImageMotion(editorEl ui.Element) {
	motion := &liveImageMotion{
		progress: ui.NewAnimated(1, workspaceMotion),
		zoom:     liveImageZoomMotion{scale: ui.NewAnimated(1, workspaceMotion)},
		del: liveImageDeleteMotion{
			progress: ui.NewAnimated(1, imageDeleteMotion),
			refresh:  func() { editorEl.Relayout(); editorEl.Repaint() },
			notifyState: func() {
				if l.imageDeleteGen != nil {
					l.imageDeleteGen.Update(func(gen uint64) uint64 { return gen + 1 })
				}
			},
		},
	}
	l.imageMotion = motion
	ui.Watch(motion.progress.Get, func(progress, _ float32) {
		if progress == 1 {
			motion.offsets = nil
		}
	})
	ui.Watch(motion.zoom.scale.Get, func(scale, previous float32) {
		// 编辑器需要重新测量图片块，后续正文才能跟随移动
		if scale != previous {
			editorEl.Relayout()
		}
	})
	ui.Watch(motion.del.progress.Get, func(progress, _ float32) {
		if !motion.del.active {
			return
		}
		if progress >= 1 {
			l.finishImageDeleteMotion()
			return
		}
		if motion.del.applyHeights(progress) {
			l.st.SetLineStyles(motion.del.motionStyles)
		}
		editorEl.Relayout()
		editorEl.Repaint()
	})
	ui.OnCleanup(func() { l.imageMotion = nil })
}

func (l *liveReader) imageDeleteActive() bool {
	return l.imageMotion != nil && l.imageMotion.del.active
}

func (l *liveReader) planImageDeleteMotion(snap editor.Snapshot, item mdxmd.ImageItem) {
	motion := l.imageMotion
	if motion == nil || ui.Current().Preferences().ReduceMotion {
		return
	}
	l.finishImageDeleteMotion()
	liveBlk, _, ok := l.liveImageBlockTarget(item)
	if !ok || len(liveBlk.images.Items) != 1 {
		return
	}
	startLine := snap.LineOf(liveBlk.start)
	lastLine := snap.LineOf(liveBlk.end)
	oldTop := l.st.LineTop(startLine)
	oldBottom := l.st.LineTop(lastLine + 1)
	if lastLine+1 == snap.LineCount() {
		oldBottom -= float64(readerBottomPadding)
	}
	oldSpan := float32(oldBottom - oldTop)
	if oldSpan <= 1 {
		return
	}
	prevLine := startLine - 1
	prevOldHeight := l.st.LineHeight
	if prevLine >= 0 {
		prevOldHeight = lineStyleHeightAt(l.st.LineStyles(), prevLine, l.st.LineHeight)
	}
	result := imageLoadResult{status: imgFailed}
	if cached, loaded := l.ctx.images.Peek(l.ctx.baseDir, item.Src); loaded {
		result = imageLoadResult{status: imgReady, src: cached}
	}
	var quoteInset float32
	if quote, quoted := l.projection.quoteAt(startLine); quoted {
		quoteInset = liveQuoteInset(l.ctx.th) * float32(quote.depth)
	}
	del := &motion.del
	del.pending = true
	del.version = snap.Version() + 1
	del.line = startLine
	del.prevLine = prevLine
	del.prevOldHeight = prevOldHeight
	del.oldSpan = oldSpan
	del.width = l.imageContentWidth(liveBlk)
	del.quoteInset = quoteInset
	del.align = liveBlk.images.Align
	del.item = item
	del.result = result
}

func (l *liveReader) prepareImageDeleteMotion(c *ui.Context, snap editor.Snapshot) {
	motion := l.imageMotion
	if motion == nil {
		return
	}
	del := &motion.del
	if !del.pending {
		if del.active && del.version != snap.Version() {
			l.finishImageDeleteMotion()
		}
		return
	}
	del.pending = false
	if del.version != snap.Version() || c.Preferences().ReduceMotion || snap.LineCount() == 0 {
		return
	}
	del.line = min(del.line, snap.LineCount()-1)
	del.active = true
	del.styles = nil
	del.motionStyles = nil
	del.progress.Jump(0)
	del.progress.Animate(1, imageDeleteMotion)
	if del.notifyState != nil {
		del.notifyState()
	}
}

func (l *liveReader) finishImageDeleteMotion() {
	motion := l.imageMotion
	if motion == nil {
		return
	}
	del := &motion.del
	del.pending = false
	if !del.active {
		return
	}
	del.active = false
	del.progress.Jump(1)
	if del.styles != nil {
		l.st.SetLineStyles(del.styles)
	}
	l.st.SetBlocks(l.blocks)
	del.styles = nil
	del.motionStyles = nil
	del.result = imageLoadResult{}
	if del.notifyState != nil {
		del.notifyState()
	}
	if del.refresh != nil {
		del.refresh()
	}
}

func (l *liveReader) applyImageDeleteStyles(styles []editor.LineStyle) []editor.LineStyle {
	motion := l.imageMotion
	if motion == nil || !motion.del.active {
		return styles
	}
	del := &motion.del
	del.styles = slices.Clone(styles)
	del.lineNewHeight = lineStyleHeightAt(styles, del.line, l.st.LineHeight)
	del.prevNewHeight = l.st.LineHeight
	if del.prevLine >= 0 {
		del.prevNewHeight = lineStyleHeightAt(styles, del.prevLine, l.st.LineHeight)
	}
	del.motionStyles = slices.Clone(styles)
	ensureLineStyleEntry(&del.motionStyles, del.line, del.lineNewHeight)
	if del.prevLine >= 0 && del.prevOldHeight != del.prevNewHeight {
		ensureLineStyleEntry(&del.motionStyles, del.prevLine, del.prevNewHeight)
	}
	del.applyHeights(del.progress.Peek())
	return del.motionStyles
}

func (del *liveImageDeleteMotion) applyHeights(progress float32) bool {
	p := min(1, max(0, progress))
	changed := false
	lineH := liveCollapsedLineHeight + (del.lineNewHeight-liveCollapsedLineHeight)*p
	if setLineStyleHeight(del.motionStyles, del.line, lineH) {
		changed = true
	}
	if del.prevLine >= 0 && del.prevOldHeight != del.prevNewHeight {
		prevH := del.prevOldHeight + (del.prevNewHeight-del.prevOldHeight)*p
		if setLineStyleHeight(del.motionStyles, del.prevLine, prevH) {
			changed = true
		}
	}
	return changed
}

func (l *liveReader) appendImageDeleteBlock(blocks []editor.Block) []editor.Block {
	motion := l.imageMotion
	if motion == nil || !motion.del.active || motion.del.oldSpan <= 0 {
		return blocks
	}
	del := &motion.del
	item := del.item
	item.Link = ""
	result := del.result
	align := del.align
	width := del.width
	quoteInset := del.quoteInset
	oldSpan := del.oldSpan
	progress := del.progress
	return slices.Insert(slices.Clone(blocks), 0, editor.Block{
		Line:   del.line,
		Above:  true,
		Height: oldSpan,
		Content: func(el ui.Element, _ editor.Block) {
			el.Style(
				s.Width(s.Fill),
				s.Height(func() float32 {
					p := min(1, max(0, progress.Get()))
					return max(0.01, oldSpan*(1-p))
				}),
				s.PaddingLeft(quoteInset),
				s.Overflow(s.Clip),
			).PassThrough(true).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Align(imageAlignToStyle(align)),
				).Children(func() {
					box := ui.Box().Style(
						s.MaxWidth(s.Percent(100)),
						s.Opacity(func() float32 {
							p := min(1, max(0, progress.Get()))
							a := max(0, 1-p*1.35)
							return a * a
						}),
						ui.LivePose(func() s.Transform {
							p := min(1, max(0, progress.Get()))
							scale := 1 - 0.08*p
							return s.Transform{
								Y:      -6 * p,
								ScaleX: scale,
								ScaleY: scale,
							}
						}),
					)
					if item.WidthPct > 0 && result.status == imgReady {
						box.Style(s.Width(s.Length(max(0, width) * imageDisplayWidthPercent(item) / 100)))
					}
					box.Children(func() {
						display := item
						if display.WidthPct > 0 && result.status == imgReady {
							display = imageFillWidth(display)
						}
						renderImageDeleteGhost(display, result)
					})
				})
			})
		},
	})
}

func renderImageDeleteGhost(item mdxmd.ImageItem, result imageLoadResult) {
	if result.status != imgReady {
		renderImageItem(item, result, nil, nil)
		return
	}
	fit := ui.Contain
	if (item.Width > 0 || item.WidthPct > 0) && item.Height > 0 {
		fit = ui.FillBox
	}
	var img *ui.ImageElement
	switch v := result.src.(type) {
	case *ui.Bitmap:
		img = ui.Image(v)
	case *ui.SVG:
		img = ui.Image(v)
	default:
		img = ui.Image(func() ui.ImageSource { return result.src })
	}
	img.Fit(fit).Style(imageDisplayStyle(item, result.src))
}

func lineStyleHeightAt(styles []editor.LineStyle, line int, fallback float32) float32 {
	for _, st := range styles {
		if st.Line == line {
			if st.LineHeight > 0 {
				return st.LineHeight
			}
			return fallback
		}
	}
	return fallback
}

func ensureLineStyleEntry(styles *[]editor.LineStyle, line int, fallbackHeight float32) {
	for _, st := range *styles {
		if st.Line == line {
			return
		}
	}
	*styles = append(*styles, editor.LineStyle{Line: line, LineHeight: fallbackHeight})
}

func setLineStyleHeight(styles []editor.LineStyle, line int, height float32) bool {
	for i := range styles {
		if styles[i].Line == line {
			if styles[i].LineHeight == height {
				return false
			}
			styles[i].LineHeight = height
			return true
		}
	}
	return false
}

func (l *liveReader) startImageZoomMotion(block liveBlock, index int, item mdxmd.ImageItem, target float32) {
	motion := l.imageMotion
	if motion == nil {
		return
	}
	zoom := &motion.zoom
	if !zoom.matches(block.start, index, item) {
		zoom.scale.Jump(imageDisplayScale(item))
	}
	zoom.blockStart, zoom.index, zoom.src = block.start, index, item.Src
	zoom.scale.Set(target)
}

func (zoom *liveImageZoomMotion) matches(blockStart, index int, item mdxmd.ImageItem) bool {
	return zoom.blockStart == blockStart && zoom.index == index && zoom.src == item.Src &&
		zoom.scale.Target() == imageDisplayScale(item)
}

func (l *liveReader) imageZoomStyles(blockStart, index int, item mdxmd.ImageItem, width float32, result imageLoadResult) liveImageStyles {
	motion := l.imageMotion
	if motion == nil || result.status != imgReady {
		return liveImageStyles{}
	}
	zoom := &motion.zoom
	if zoom.scale.Peek() == zoom.scale.Target() || !zoom.matches(blockStart, index, item) {
		return liveImageStyles{}
	}
	scale := func() float32 {
		current := zoom.scale.Get()
		if zoom.matches(blockStart, index, item) {
			return current
		}
		return imageDisplayScale(item)
	}
	if item.WidthPct > 0 {
		styles := liveImageStyles{wrapper: []s.Attr{s.Width(func() float32 {
			return max(0, width) * imageDisplayWidthPercentAtScale(item, scale()) / 100
		})}}
		if item.Height > 0 {
			styles.image = []s.Attr{s.Height(func() float32 { return item.Height * scale() })}
		}
		return styles
	}
	imageWidth, _ := imageUnscaledDisplaySize(item, result.src)
	if imageWidth <= 0 {
		return liveImageStyles{}
	}
	return liveImageStyles{image: []s.Attr{s.Width(func() float32 { return imageWidth * scale() })}}
}

// startImageAlignMotion records the old and new align positions before the
// source edit rebuilds the image block, then animates the remaining offset away.
func (l *liveReader) startImageAlignMotion(block liveBlock, from, to mdxmd.ImageAlign) {
	motion := l.imageMotion
	if motion == nil || from == to {
		return
	}
	offsets := l.imageAlignOffsets(block, from, to)
	if !hasImageOffset(offsets) {
		return
	}
	if motion.blockStart == block.start && motion.firstSrc == block.images.Items[0].Src {
		remaining := 1 - motion.progress.Peek()
		for index := range offsets {
			if index < len(motion.offsets) {
				offsets[index] += motion.offsets[index] * remaining
			}
		}
	}
	motion.blockStart = block.start
	motion.firstSrc = block.images.Items[0].Src
	motion.align = to
	motion.offsets = offsets
	motion.progress.Jump(0)
	motion.progress.Animate(1, workspaceMotion)
}

func (l *liveReader) imageAlignOffsets(block liveBlock, from, to mdxmd.ImageAlign) []float32 {
	width := l.imageContentWidth(block)
	offsets := make([]float32, len(block.images.Items))
	if width <= 0 {
		return offsets
	}
	widths := make([]float32, len(block.images.Items))
	for index, item := range block.images.Items {
		src, ok := l.ctx.images.Peek(l.ctx.baseDir, item.Src)
		if !ok {
			return offsets
		}
		widths[index] = imageRenderedWidth(item, src, width)
		if widths[index] <= 0 {
			return offsets
		}
	}
	if !block.images.Inline {
		for index, imageWidth := range widths {
			offsets[index] = imageAlignX(from, width, imageWidth) - imageAlignX(to, width, imageWidth)
		}
		return offsets
	}

	const gap float32 = 8
	for start := 0; start < len(widths); {
		lineWidth, end := float32(0), start
		for end < len(widths) {
			if end > start && lineWidth+gap+widths[end] > width {
				break
			}
			if end > start {
				lineWidth += gap
			}
			lineWidth += widths[end]
			end++
		}
		delta := imageAlignX(from, width, lineWidth) - imageAlignX(to, width, lineWidth)
		for index := start; index < end; index++ {
			offsets[index] = delta
		}
		start = end
	}
	return offsets
}

func (l *liveReader) imageContentWidth(block liveBlock) float32 {
	width := l.st.TextWidth()
	if quote, ok := l.projection.quoteAt(l.st.Buffer.Snapshot().LineOf(block.start)); ok {
		width -= liveQuoteInset(l.ctx.th) * float32(quote.depth)
	}
	return width
}

func (l *liveReader) imageAlignPose(block liveBlock, index int) []s.Attr {
	motion := l.imageMotion
	if motion == nil || motion.blockStart != block.start || motion.firstSrc != block.images.Items[0].Src ||
		motion.align != block.images.Align ||
		len(motion.offsets) != len(block.images.Items) {
		return nil
	}
	offset := motion.offsets[index]
	if offset == 0 {
		return nil
	}
	progress := motion.progress
	return []s.Attr{ui.LivePose(func() s.Transform {
		return s.Transform{X: offset * (1 - progress.Get())}
	})}
}

func imageRenderedWidth(item mdxmd.ImageItem, src ui.ImageSource, available float32) float32 {
	if item.WidthPct > 0 {
		return min(available, available*imageDisplayWidthPercent(item)/100)
	}
	naturalWidth, naturalHeight := imageNaturalSize(src)
	width := naturalWidth
	switch {
	case item.Width > 0:
		width = item.Width
	case item.Height > 0 && naturalWidth > 0 && naturalHeight > 0:
		width = item.Height * naturalWidth / naturalHeight
	}
	width *= imageDisplayScale(item)
	if width <= 0 {
		return 0
	}
	return min(available, width)
}

func imageAlignX(align mdxmd.ImageAlign, available, content float32) float32 {
	free := max(0, available-content)
	switch align {
	case mdxmd.ImageAlignCenter:
		return free / 2
	case mdxmd.ImageAlignEnd:
		return free
	default:
		return 0
	}
}

func hasImageOffset(offsets []float32) bool {
	for _, offset := range offsets {
		if offset != 0 {
			return true
		}
	}
	return false
}
