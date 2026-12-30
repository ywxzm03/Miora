package ui

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/markdownview"
)

type liveTableMotion struct {
	progress     *ui.Animated
	refresh      func()
	pending      *liveTableChange
	transition   *liveTableTransition
	styles       []editor.LineStyle
	motionStyles []editor.LineStyle
}

type liveTableChange struct {
	before      []liveGridRow
	version     uint64
	row, column int
	delta       int
	x, top      float32
	landing     int
	lead, gap   float32
}

type liveTableTransition struct {
	header     liveGridRow
	tail       int
	tailStart  int
	removed    bool
	structural bool
	shrinking  bool
	x          float32
	lead       float32
	width      float32
	rows       []liveTableTrack
	columns    []liveTableTrack
	paint      [][]liveTableCellPaint
	lineTrack  map[int]int
	gap        float32
}

type liveTableTrack struct {
	before, after int
	from, to      float32
}

type liveTableCellPaint func(*ui.Painter, ui.Rect, float32, float32)

func (l *liveReader) mountTableMotion(el ui.Element) {
	motion := &liveTableMotion{
		progress: ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 230 * time.Millisecond, Bounce: 0.14}}),
		refresh:  func() { el.Relayout(); el.Repaint() },
	}
	l.tableMotion = motion
	ui.Watch(motion.progress.Get, func(progress, _ float32) {
		if motion.transition == nil {
			return
		}
		if progress == 1 {
			l.finishTableMotion()
			return
		}
		if motion.applyHeights(progress, l.ctx.th.FontSize) {
			if l.projection.windowed {
				l.st.PatchLineStyles(l.projection.winFirst, l.projection.winLast, motion.motionStyles)
			} else {
				l.st.SetLineStyles(motion.motionStyles)
			}
		}
		if len(motion.transition.lineTrack) > 0 || motion.transition.gap > 0 {
			el.Relayout()
		}
		el.Repaint()
	})
	ui.OnCleanup(func() { l.tableMotion = nil })
}

func (l *liveReader) planTableMotion(row liveGridRow, index, column, delta int) {
	motion := l.tableMotion
	if motion == nil || ui.Current().Preferences().ReduceMotion {
		return
	}
	l.finishTableMotion()
	header := l.tableRowAt(row.line) - row.index
	if header < 0 {
		return
	}
	before := l.grid[header : header+row.rowCount]
	left, ok := l.tableLeft(before[0])
	if !ok {
		return
	}
	motion.pending = &liveTableChange{
		before: before, version: l.st.Buffer.Version() + 1, row: index, column: column, delta: delta,
		x: left, top: l.tableRowY(before[0]),
	}
}

func (l *liveReader) planWholeTableMotion(header liveGridRow, after, landing int) {
	l.planTableMotion(header, -1, -1, -1)
	if l.tableMotion != nil && l.tableMotion.pending != nil {
		change := l.tableMotion.pending
		change.landing = landing
		change.lead = change.top - l.lineY(landing)
		change.gap = l.lineY(after) - change.top
	}
}

func (l *liveReader) prepareTableMotion(c *ui.Context, snap editor.Snapshot) {
	motion := l.tableMotion
	if motion == nil {
		return
	}
	change := motion.pending
	motion.pending, motion.transition = nil, nil
	motion.styles, motion.motionStyles = nil, nil
	if change == nil || change.version != snap.Version() || c.Preferences().ReduceMotion {
		return
	}
	header := l.tableRowAt(change.before[0].line)
	wantRows, wantColumns := len(change.before), change.before[0].columns
	if change.row >= 0 {
		wantRows += change.delta
	}
	if change.column >= 0 {
		wantColumns += change.delta
	}
	var after []liveGridRow
	removeTable := change.delta < 0 && change.row < 0 && change.column < 0
	if !removeTable {
		if header < 0 || l.grid[header].rowCount != wantRows || l.grid[header].columns != wantColumns {
			return
		}
		after = l.grid[header : header+wantRows]
	}
	transition := newLiveTableTransition(c, change, after, l.ctx, float32(l.st.ViewportHeight()))
	if transition.removed {
		transition.tail = change.landing
	}
	motion.transition = transition
	motion.progress.Jump(0)
	if transition.structural {
		motion.progress.Animate(1, ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.08}})
	} else {
		motion.progress.Set(1)
	}
}

func (l *liveReader) finishTableMotion() {
	motion := l.tableMotion
	if motion == nil || motion.transition == nil {
		return
	}
	transition := motion.transition
	motion.transition = nil
	motion.progress.Jump(1)
	if len(transition.lineTrack) > 0 {
		l.st.SetLineStyles(motion.styles)
	}
	if transition.gap > 0 {
		l.st.SetBlocks(l.blocks)
	}
	motion.styles, motion.motionStyles = nil, nil
	motion.refresh()
}

func (l *liveReader) setTableMotionStyles(styles []editor.LineStyle) {
	if motion := l.tableMotion; motion != nil && motion.transition != nil && len(motion.transition.lineTrack) > 0 {
		motion.styles = slices.Clone(styles)
		motion.motionStyles = slices.Clone(styles)
		motion.applyHeights(motion.progress.Peek(), l.ctx.th.FontSize)
		styles = motion.motionStyles
	} else {
		styles = l.applyImageDeleteStyles(styles)
	}
	if l.projection.windowed {
		l.st.PatchLineStyles(l.projection.winFirst, l.projection.winLast, styles)
	} else {
		l.st.SetLineStyles(styles)
	}
}

func (m *liveTableMotion) applyHeights(progress, fontSize float32) bool {
	progress = m.transition.geometryProgress(progress)
	changed := false
	for index, st := range m.motionStyles {
		if track, ok := m.transition.lineTrack[st.Line]; ok {
			height := max(1, m.transition.rows[track].size(progress)) / fontSize
			if st.LineHeight != height {
				m.motionStyles[index].LineHeight = height
				changed = true
			}
		}
	}
	return changed
}

func (l *liveReader) setTableMotionBlocks() {
	blocks := l.blocks
	if motion := l.tableMotion; motion != nil && motion.transition != nil && motion.transition.gap > 0 {
		transition := motion.transition
		height := func() float32 { return max(0.01, transition.gap*(1-motion.progress.Get())) }
		blocks = slices.Insert(slices.Clone(blocks), 0, editor.Block{
			Line:    transition.tail,
			Above:   transition.removed,
			Height:  transition.gap,
			Content: func(el ui.Element, _ editor.Block) { el.Style(style.Height(height)).PassThrough(true) },
		})
	}
	blocks = l.appendImageDeleteBlock(blocks)
	l.st.SetBlocks(blocks)
}

func newLiveTableTransition(c *ui.Context, change *liveTableChange, after []liveGridRow, ctx *previewRenderCtx, viewport float32) *liveTableTransition {
	widths := func(row liveGridRow) []float32 {
		out := make([]float32, len(row.cells))
		for index, cell := range row.cells {
			out[index] = cell.width
		}
		return out
	}
	heights := func(rows []liveGridRow) []float32 {
		out := make([]float32, len(rows))
		for index, row := range rows {
			out[index] = row.height
		}
		return out
	}
	oldHeader := change.before[0]
	header, tail := oldHeader, oldHeader.line
	if len(after) > 0 {
		header, tail = after[0], after[len(after)-1].line
	}
	rows := liveTableTracks(heights(change.before), heights(after), change.row, change.delta)
	columns := liveTableTracks(widths(oldHeader), widths(header), change.column, change.delta)
	transition := &liveTableTransition{
		header: header, tail: tail, removed: len(after) == 0, x: change.x,
		structural: change.delta != 0, shrinking: change.delta < 0, lead: change.lead,
		rows: rows, columns: columns, paint: make([][]liveTableCellPaint, len(rows)), lineTrack: map[int]int{},
	}
	if len(after) > 0 {
		transition.tailStart = after[len(after)-1].lineStart
	}
	for _, cell := range header.cells {
		transition.width += cell.width
	}
	oldY, newY := change.top, change.top
	for index, row := range rows {
		if row.after < 0 {
			transition.gap += row.from
		} else if row.from != row.to {
			transition.lineTrack[after[row.after].line] = index
		}
		if min(oldY, newY) < viewport*2 && max(oldY+row.from, newY+row.to) > -viewport {
			transition.paint[index] = make([]liveTableCellPaint, len(columns))
			for col, column := range columns {
				oldCell := liveMotionCell(change.before, row.before, column.before)
				newCell := liveMotionCell(after, row.after, column.after)
				transition.paint[index][col] = shapeLiveMotionCell(c, ctx, transition.header, oldCell, newCell, row.before == 0, row.after == 0)
			}
		}
		oldY, newY = oldY+row.from, newY+row.to
	}
	if transition.removed {
		transition.gap = max(transition.gap, change.gap)
	}
	return transition
}

func (t *liveTableTransition) geometryProgress(progress float32) float32 {
	if t.shrinking {
		return min(1, progress)
	}
	return progress
}

func liveTableTracks(before, after []float32, inserted, delta int) []liveTableTrack {
	tracks := make([]liveTableTrack, 0, max(len(before), len(after)))
	for old, next := 0, 0; old < len(before) || next < len(after); {
		switch {
		case delta > 0 && next == inserted:
			tracks = append(tracks, liveTableTrack{before: -1, after: next, to: after[next]})
			next++
		case len(after) == 0 || delta < 0 && old == inserted:
			tracks = append(tracks, liveTableTrack{before: old, after: -1, from: before[old]})
			old++
		default:
			tracks = append(tracks, liveTableTrack{before: old, after: next, from: before[old], to: after[next]})
			old++
			next++
		}
	}
	return tracks
}

func (t liveTableTrack) size(progress float32) float32 {
	return max(0, t.from+(t.to-t.from)*progress)
}

func liveMotionCell(rows []liveGridRow, row, column int) *liveGridCell {
	if row < 0 || column < 0 || row >= len(rows) || column >= len(rows[row].cells) {
		return nil
	}
	return &rows[row].cells[column]
}

func shapeLiveMotionCell(c *ui.Context, ctx *previewRenderCtx, row liveGridRow, old, next *liveGridCell, oldHeader, nextHeader bool) liveTableCellPaint {
	cell := next
	header := nextHeader
	if cell == nil {
		cell, header = old, oldHeader
	}
	if cell == nil || len(cell.pieces) == 0 {
		return nil
	}
	paint, nextWidth := shapeLiveMotionText(c, ctx, row, cell, old, next, header)
	if !liveMotionRewraps(old, next, oldHeader, nextHeader) {
		return paint
	}
	before, oldWidth := shapeLiveMotionText(c, ctx, row, old, old, next, oldHeader)
	return func(p *ui.Painter, box ui.Rect, progress, opacity float32) {
		room := max(1, box.W-2*row.padX)
		useBefore := progress < 0.5
		switch {
		case next.width < old.width:
			useBefore = room >= oldWidth
		case next.width > old.width:
			useBefore = room < nextWidth
		}
		if useBefore {
			before(p, box, progress, opacity)
		} else {
			paint(p, box, progress, opacity)
		}
	}
}

func liveMotionRewraps(old, next *liveGridCell, oldHeader, nextHeader bool) bool {
	if old == nil || next == nil || old.width == next.width && oldHeader == nextHeader {
		return false
	}
	if slices.ContainsFunc(next.pieces, func(piece richPiece) bool { return piece.obj != nil }) {
		return false
	}
	return oldHeader != nextHeader || !slices.EqualFunc(old.carets, next.carets, func(before, after liveTableCellCaret) bool {
		return before.y == after.y
	})
}

func shapeLiveMotionText(c *ui.Context, ctx *previewRenderCtx, row liveGridRow, cell, old, next *liveGridCell, header bool) (liveTableCellPaint, float32) {
	th := ctx.th
	attrs := liveTableTextStyle(th, header)
	if th.Font == "" {
		attrs = style.Of(attrs, style.Font(c.Theme().Font))
	}
	spans := flattenRichPieces(cell.pieces, th)
	faded := make([]ui.Span, len(spans))
	width := max(1, cell.width-2*row.padX)
	base := c.ShapeRichText(spans, attrs, width)
	layout := *base
	layout.Lines = slices.Clone(base.Lines)
	for index := range layout.Lines {
		layout.Lines[index].Glyphs = slices.Clone(base.Lines[index].Glyphs)
	}
	objects := make(map[int]*markdown.InlineObject)
	runeAt := 0
	for _, piece := range cell.pieces {
		if piece.obj != nil {
			objects[runeAt] = piece.obj
			runeAt++
		}
		for _, span := range piece.spans {
			runeAt += utf8.RuneCountInString(span.Text)
		}
	}
	return func(p *ui.Painter, box ui.Rect, progress, opacity float32) {
		if opacity <= 0 {
			return
		}
		x, y := box.X+row.padX, box.Y+row.padY
		for index, line := range base.Lines {
			from := liveMotionTextOffset(old, next, line.Width, row.padX, line.RTL)
			to := liveMotionTextOffset(next, old, line.Width, row.padX, line.RTL)
			dx := from + (to-from)*progress - line.X
			layout.Lines[index].X = line.X + dx
			for glyph, baseGlyph := range line.Glyphs {
				layout.Lines[index].Glyphs[glyph].X = baseGlyph.X + dx
				if obj := objects[baseGlyph.Cluster]; baseGlyph.Object && obj != nil && obj.Draw != nil {
					obj.Draw(p, ui.Rect{X: x + baseGlyph.X + dx, Y: y + baseGlyph.Y - obj.Height, W: obj.Width, H: obj.Height + obj.Depth})
				}
			}
		}
		ink := spans
		if opacity < 1 {
			for index, span := range spans {
				span.Style = style.Of(span.Style, style.Opacity(opacity))
				faded[index] = span
			}
			ink = faded
		}
		p.TextSpans(&layout, ink, x, y, th.Text)
	}, base.Width
}

func liveMotionTextOffset(cell, fallback *liveGridCell, lineWidth, padding float32, rtl bool) float32 {
	if cell == nil {
		cell = fallback
	}
	room := max(0, cell.width-2*padding-lineWidth)
	switch cell.align {
	case parser.AlignCenter:
		return room / 2
	case parser.AlignRight:
		if !rtl {
			return room
		}
	default:
		if rtl {
			return room
		}
	}
	return 0
}

func (l *liveReader) drawTableMotion(p *ui.Painter, bounds ui.Rect) int {
	motion := l.tableMotion
	if motion == nil || motion.transition == nil {
		return -1
	}
	transition := motion.transition
	progress := transition.geometryProgress(motion.progress.Peek())
	line := -1
	var box ui.Rect
	if transition.removed {
		box.X, box.Y = bounds.X+transition.x, bounds.Y+l.lineY(transition.tail)+transition.lead
	} else {
		left, ok := l.tableLeft(transition.header)
		if !ok {
			return -1
		}
		box.X, box.Y = bounds.X+left, bounds.Y+l.tableRowY(transition.header)
		line = transition.header.line
	}
	for _, column := range transition.columns {
		box.W += column.size(progress)
	}
	for _, row := range transition.rows {
		box.H += row.size(progress)
	}
	if box.H < 1 {
		return line
	}
	columnScale := float32(1)
	if transition.structural && box.W > 0 {
		columnScale = transition.width / box.W
		box.W = transition.width
	}
	background, border := appPalette.EditorBg, l.ctx.th.TableBorder
	backdrop := box
	if transition.structural && !transition.removed {
		if transition.tailStart >= 0 {
			tail := len(transition.rows) - 1
			if transition.rows[tail].after < 0 {
				tail--
			}
			height := max(1, transition.rows[tail].size(progress))
			tailTop := l.lineY(transition.tail)
			if transition.tail == transition.header.line {
				tailTop = l.tableRowY(transition.header)
			}
			backdrop.H = max(backdrop.H, bounds.Y+tailTop+height-backdrop.Y)
		}
	}
	p.Fill(backdrop, background, 0)
	p.Clip(box, liveTableRadius, func() {
		y := box.Y
		lastRule := y
		for index, row := range transition.rows {
			height := row.size(progress)
			if transition.removed {
				height = row.from
			}
			if height <= 0 {
				continue
			}
			if y >= min(bounds.Y+bounds.H, box.Y+box.H) {
				break
			}
			if y+height < bounds.Y {
				y += height
				continue
			}
			header := float32(0)
			if row.before == 0 {
				header = 1 - progress
				if transition.removed {
					header = 1
				}
			}
			if row.after == 0 {
				header += progress
			}
			if header > 0 {
				p.Fill(ui.Rect{X: box.X, Y: y, W: box.W, H: height}, l.ctx.th.TableHeader.Alpha(min(1, header)), 0)
			}
			if y-lastRule >= 1 {
				p.Fill(ui.Rect{X: box.X, Y: y - 1, W: box.W, H: 1}, border, 0)
				lastRule = y
			}
			x := box.X
			for col, column := range transition.columns {
				width := column.size(progress) * columnScale
				if width <= 0 {
					continue
				}
				cell := ui.Rect{X: x, Y: y, W: width, H: height}
				if paints := transition.paint[index]; len(paints) > 0 && paints[col] != nil {
					opacity := float32(1)
					if !transition.removed && (row.after < 0 || column.after < 0) {
						opacity = max(0, 1-progress*1.4)
					}
					p.Clip(cell, 0, func() { paints[col](p, cell, progress, opacity) })
				}
				x += width
			}
			y += height
		}
		x := box.X
		previous := x
		for _, column := range transition.columns[:len(transition.columns)-1] {
			x += column.size(progress) * columnScale
			if x-previous >= 1 && x < box.X+box.W {
				p.Fill(ui.Rect{X: x, Y: box.Y, W: 1, H: box.H}, border, 0)
				previous = x
			}
		}
	})
	p.Border(box, border, 1, liveTableRadius)
	return line
}
