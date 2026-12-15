package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	mdxmd "mdx/internal/markdown"
)

type liveImageMotion struct {
	blockStart int
	firstSrc   string
	align      mdxmd.ImageAlign
	offsets    []float32
	progress   *ui.Animated
	zoom       liveImageZoomMotion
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
	ui.OnCleanup(func() { l.imageMotion = nil })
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
