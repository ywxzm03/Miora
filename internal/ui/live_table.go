package ui

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/l10n"
	"github.com/ywxzm03/Miora/internal/markdownview"
)

const (
	liveTableCellPadX    = 0.4
	liveTableCellPadY    = 0.2
	liveTableMinColumn   = 32
	liveTableColumnSlack = 2
	liveTableReadColumns = 4
	liveTableRadius      = 8
	liveTableMargin      = 8
)

type liveGridCell struct {
	liveTableCell
	pieces       []richPiece
	column       int
	width        float32
	carets       []liveTableCellCaret
	sourceBox    *editor.ReplacementText
	sourceCarets []liveTableCellCaret
}

type liveTableCellCaret struct {
	x, y, height float32
	source       int
}

type liveGridRow struct {
	liveTableRow
	cells     []liveGridCell
	line      int
	lineStart int
	lineEnd   int
	index     int
	rowCount  int
	height    float32
	padX      float32
	padY      float32
	columns   int
	viewport  float32
	width     float32
	scrollX   float32
	// 表头记录整张表的列宽和各列内容所需宽度
	columnWidths  []float32
	naturalWidths []float32
}

type liveTableScrollDrag struct {
	line    int
	version uint64
	grabX   float32
	active  bool
}

func (l *liveReader) createTableOnEnter() bool {
	sel := l.st.Selection()
	if l.st.ReadOnly || sel.Anchor != sel.Head || l.inCode(sel.Head) || l.blockLine >= 0 {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	if sel.Head != snap.LineEnd(line) {
		return false
	}
	row := strings.TrimRight(snap.Line(line), " \t")
	if len(row) < 3 || row[0] != '|' || row[len(row)-1] != '|' || row[len(row)-2] == '\\' {
		return false
	}
	for _, existing := range l.grid {
		if existing.line == line {
			return false
		}
	}
	if len(l.st.Selections()) != 1 {
		return false
	}

	columns := 0
	for i := 1; i < len(row); i++ {
		if row[i] == '|' && row[i-1] != '\\' {
			columns++
		}
	}
	delimiter := "\n|" + strings.Repeat(" --- |", columns)
	body := "\n" + emptyLiveTableRow(columns)
	// A blank line keeps following prose out of the new table.
	if line+1 < snap.LineCount() && strings.TrimSpace(snap.Line(line+1)) != "" {
		body += "\n"
	}
	l.st.Insert(delimiter + body)
	at := sel.Head + len(delimiter) + len("\n|")
	l.st.Select(at, at)
	return true
}

func emptyLiveTableRow(columns int) string {
	return "|" + strings.Repeat(" |", columns)
}

func (l *liveReader) tableRowShortcut(ev editor.InputEvent) bool {
	insert := ev.Mods == ui.Cmd && ev.Key == ui.KeyEnter
	remove := ev.Mods == ui.Cmd|ui.Shift && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete)
	if ev.Kind != editor.InputKeyDown || !(insert || remove) || len(l.grid) == 0 || l.st.ReadOnly {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	head := l.st.Cursor()
	line := snap.LineOf(head)
	i := sort.Search(len(l.grid), func(i int) bool { return l.grid[i].line >= line })
	if i == len(l.grid) || l.grid[i].line != line || len(l.st.Selections()) != 1 {
		return false
	}
	row := l.grid[i]
	column := len(row.cells) - 1
	for j, cell := range row.cells {
		if head <= cell.end {
			column = j
			break
		}
	}
	if insert {
		l.insertTableRow(snap, row, column, false)
		return true
	}
	// A table keeps its header and delimiter; only the menu removes the table
	if row.header && row.rowCount == 1 {
		return true
	}
	return l.deleteTableRow(snap, i, column)
}

func (l *liveReader) deleteTableRow(snap editor.Snapshot, i, column int) bool {
	row := l.grid[i]
	if row.header && row.rowCount == 1 {
		return false
	}
	l.planTableMotion(row, row.index, -1, -1)
	if row.header {
		next := l.grid[i+1]
		// A Markdown table needs a header and delimiter. Promote its first body row.
		fields := liveTableFields(snap.Slice(next.start, next.end), row.columns)
		if len(fields) > row.columns {
			last := row.columns - 1
			fields[last] = strings.Join(fields[last:], " \\| ")
			fields = fields[:row.columns]
		}
		text, caret := formatLiveTableFields(fields, column)
		l.st.ApplyEdits([]editor.Edit{
			{Start: row.start, End: row.end, Text: text},
			{Start: next.lineStart - 1, End: next.lineEnd},
		}, row.start+caret, row.start+caret)
		return true
	}
	start, end := row.lineStart, snap.LineStart(row.line+1)
	var at int
	if row.index+1 < row.rowCount {
		next := l.grid[i+1]
		at = next.cells[min(column, len(next.cells)-1)].start - (end - start)
	} else {
		prev := l.grid[i-1]
		at = prev.cells[min(column, len(prev.cells)-1)].start
		if row.line+1 == snap.LineCount() {
			start-- // The final row has no newline after it.
		}
	}
	l.st.ReplaceRange(start, end, "", at)
	return true
}

func (l *liveReader) layoutTables(c *ui.Context, snap editor.Snapshot, width float32, reuseWidths bool) []liveGridRow {
	th := l.ctx.th
	line := th.FontSize * th.LineHeight
	padX := float32(math.Round(float64(line * liveTableCellPadX)))
	padY := float32(math.Round(float64(line * liveTableCellPadY)))
	width = max(float32(liveTableMinColumn), width)

	var grid []liveGridRow
	for _, rows := range l.projection.tables {
		if len(rows) == 0 {
			continue
		}
		columns := 0
		for _, row := range rows {
			columns = max(columns, len(row.cells))
		}
		if columns == 0 {
			continue
		}

		tablePadX := padX
		if columns >= 7 {
			tablePadX = float32(math.Round(float64(line * 0.24)))
		}
		availWidth := width
		if quote, quoted := l.projection.quoteAt(snap.LineOf(rows[0].start)); quoted {
			availWidth = max(float32(liveTableMinColumn), width-liveQuoteInset(th)*float32(quote.depth))
		}
		firstLine := snap.LineOf(rows[0].start)
		for _, indent := range l.projection.listIndents {
			if indent.line == firstLine {
				availWidth = max(float32(liveTableMinColumn), availWidth-th.FontSize*th.ListIndent*float32(indent.depth))
				break
			}
		}

		// 1.每格只构建一次富文本，供宽度、行高和绘制复用
		gridRows := make([]liveGridRow, len(rows))
		for rowIndex, row := range rows {
			lineNumber := snap.LineOf(row.start)
			gridRow := liveGridRow{
				liveTableRow: row,
				line:         lineNumber,
				lineStart:    snap.LineStart(lineNumber),
				lineEnd:      snap.LineEnd(lineNumber),
				index:        rowIndex,
				rowCount:     len(rows),
				padX:         tablePadX,
				padY:         padY,
				columns:      columns,
			}
			for column, cell := range row.cells {
				base := richStyle{size: th.FontSize, color: th.Text}
				if row.header {
					base.weight = th.StrongWeight
				}
				gridRow.cells = append(gridRow.cells, liveGridCell{
					liveTableCell: cell,
					pieces:        buildRichPieces(cell.inlines, base, l.ctx, snap.String()),
					column:        column,
				})
			}
			gridRows[rowIndex] = gridRow
		}

		natural := make([]float32, columns)
		least := make([]float32, columns)
		for c := range natural {
			natural[c], least[c] = liveTableMinColumn, liveTableMinColumn
		}
		for _, row := range gridRows {
			weight := s.Weight(0)
			if row.header {
				weight = th.StrongWeight
			}
			for _, cell := range row.cells {
				contentWidth, _ := measureRichPieces(c, cell.pieces, th, weight, 0)
				want := float32(math.Ceil(float64(contentWidth + 2*tablePadX + liveTableColumnSlack)))
				natural[cell.column] = max(natural[cell.column], want)
				readable := min(want, float32(math.Ceil(float64(line*liveTableReadColumns))))
				least[cell.column] = max(least[cell.column], readable)
			}
		}

		// 2.内容放得下时沿用列宽，避免输入时挤压相邻单元格
		var colWidth []float32
		if reuseWidths {
			colWidth = l.reuseTableColumnWidths(gridRows[0], natural, availWidth)
		}
		if colWidth == nil {
			colWidth = liveTableColumnWidths(natural, least, availWidth)
		}
		header := &gridRows[0]
		header.columnWidths, header.naturalWidths = colWidth, natural
		header.viewport = availWidth
		for _, w := range colWidth {
			header.width += w
		}
		if old := l.tableRowAt(header.line); old >= 0 && l.grid[old].header {
			header.scrollX = min(l.grid[old].scrollX, header.maxScrollX())
		}
		for rowIndex := range gridRows {
			for column := range gridRows[rowIndex].cells {
				gridRows[rowIndex].cells[column].width = colWidth[column]
			}
		}

		// 3.每一行按最高单元格确定行高
		rowHeights := make([]float32, len(rows))
		defaultHeight := float32(math.Ceil(float64(line + 2*padY)))
		for i := range rowHeights {
			rowHeights[i] = defaultHeight
		}
		for rowIndex := range gridRows {
			row := &gridRows[rowIndex]
			weight := s.Weight(0)
			if row.header {
				weight = th.StrongWeight
			}
			for column := range row.cells {
				cell := &row.cells[column]
				innerWidth := max(float32(1), colWidth[cell.column]-2*tablePadX)
				fitInlineImages(cell.pieces, innerWidth)
				_, contentHeight := measureRichPieces(c, cell.pieces, th, weight, innerWidth)
				rowHeights[rowIndex] = max(rowHeights[rowIndex], float32(math.Ceil(float64(contentHeight+2*padY))))
				cell.layoutSource(c, snap.Slice(cell.start, cell.end), th, row.header, tablePadX, padY, innerWidth)
				if cell.sourceBox != nil {
					height := cell.sourceBox.Layout.Height + 2*padY
					rowHeights[rowIndex] = max(rowHeights[rowIndex], float32(math.Ceil(float64(height))))
				}
			}
		}

		// 4.保存跨行复用的网格信息
		for rowIndex := range gridRows {
			row := &gridRows[rowIndex]
			row.height = rowHeights[rowIndex]
			for column := range row.cells {
				cell := &row.cells[column]
				cell.carets = cell.sourceCarets
			}
		}
		grid = append(grid, gridRows...)
	}
	return grid
}

func (row liveGridRow) maxScrollX() float32 {
	return max(0, row.width-row.viewport)
}

// scrollTable keeps wide-table scrolling local to the grid under the pointer.
func (l *liveReader) scrollTable(ev ui.ScrollEvent) bool {
	dx := ev.DX
	if dx == 0 && ev.Mods&ui.Shift != 0 {
		dx = ev.DY
	}
	if dx == 0 || ev.Mods&ui.Shift == 0 && math.Abs(float64(dx)) < math.Abs(float64(ev.DY)) {
		return false
	}
	for index := 0; index < len(l.grid); {
		header := &l.grid[index]
		index += header.rowCount
		frame, ok := l.wideTableFrame(header)
		frame.H += liveTableMargin
		if !ok || !frame.Contains(ui.Point{X: ev.X, Y: ev.Y}) {
			continue
		}
		l.setTableScroll(header, header.scrollX+dx)
		return true
	}
	return false
}

func (l *liveReader) wideTableFrame(header *liveGridRow) (ui.Rect, bool) {
	if header.maxScrollX() < 1 {
		return ui.Rect{}, false
	}
	left, ok := l.tableLeft(*header)
	last := l.grid[l.tableRowAt(header.line)+header.rowCount-1]
	top := l.tableRowY(*header)
	return ui.Rect{X: left + header.scrollX, Y: top, W: header.viewport, H: l.tableRowY(last) + last.height - top}, ok
}

func (l *liveReader) tableTopMargin(row liveGridRow) float32 {
	if row.header && row.line > 0 && !(l.blockInsert.active && l.blockInsert.top && l.blockInsert.blockStart == row.start) {
		return liveTableMargin
	}
	return 0
}

// tableRowY excludes the empty space above the header from the table frame.
func (l *liveReader) tableRowY(row liveGridRow) float32 {
	return l.lineY(row.line) + l.tableTopMargin(row)
}

// tableLeft returns the table's unscrolled left edge in editor coordinates.
// When the first cell is active its editable caret includes cell padding and
// alignment, which must be removed to keep hit testing and borders aligned.
func (l *liveReader) tableLeft(row liveGridRow) (float32, bool) {
	if len(row.cells) == 0 {
		return 0, false
	}
	caret, ok := l.st.Rect(row.cells[0].start)
	if !ok {
		return 0, false
	}
	first := row.cells[0]
	if l.cell == first.liveRange && first.sourceBox != nil {
		x, _, _ := first.sourceBox.Layout.CaretAt(ui.TextCaretPosition{Index: 0})
		caret.X -= row.padX + x
	}
	return caret.X, true
}

func (l *liveReader) tableScrollPointer(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputPointerDown && ev.Button == 0 && ev.Mods == 0 {
		for index := 0; index < len(l.grid); {
			header := &l.grid[index]
			index += header.rowCount
			frame, ok := l.wideTableFrame(header)
			track := ui.Rect{X: frame.X, Y: frame.Y + frame.H, W: frame.W, H: liveTableMargin}
			if !ok || !track.Contains(ui.Point{X: ev.X, Y: ev.Y}) {
				continue
			}
			thumb := liveTableScrollThumb(frame, *header)
			grabX := thumb.W / 2
			if ev.X >= thumb.X && ev.X < thumb.X+thumb.W {
				grabX = ev.X - thumb.X
			}
			l.tableScrollDrag = liveTableScrollDrag{line: header.line, version: l.version, grabX: grabX, active: true}
			l.setTableScroll(header, (ev.X-frame.X-grabX)/(frame.W-thumb.W)*header.maxScrollX())
			return true
		}
	}
	drag := l.tableScrollDrag
	if !drag.active {
		return false
	}
	if ev.Kind == editor.InputPointerUp {
		l.tableScrollDrag = liveTableScrollDrag{}
		return true
	}
	if ev.Kind != editor.InputPointerMove || l.st.Buffer.Version() != drag.version {
		l.tableScrollDrag = liveTableScrollDrag{}
		return false
	}
	if index := l.tableRowAt(drag.line); index >= 0 {
		header := &l.grid[index]
		if frame, ok := l.wideTableFrame(header); ok {
			thumb := liveTableScrollThumb(frame, *header)
			l.setTableScroll(header, (ev.X-frame.X-drag.grabX)/(frame.W-thumb.W)*header.maxScrollX())
		}
	}
	return true
}

func (l *liveReader) setTableScroll(header *liveGridRow, offset float32) {
	offset = min(header.maxScrollX(), max(0, offset))
	if header.scrollX == offset {
		return
	}
	l.finishTableMotion()
	header.scrollX = offset
	styles := l.st.LineStyles()
	first := l.tableRowAt(header.line)
	tail := l.grid[first+header.rowCount-1].line
	for i := range styles {
		if styles[i].ClipWidth > 0 && styles[i].Line >= header.line && styles[i].Line <= tail {
			styles[i].Inset = styles[i].ClipLeft - offset
		}
	}
	l.setTableMotionStyles(styles)
}

func (l *liveReader) revealTableCaret(line, at int) {
	index := l.tableRowAt(line)
	if index < 0 {
		return
	}
	header := &l.grid[index-l.grid[index].index]
	if header.maxScrollX() < 1 {
		return
	}
	caret, ok := l.st.Rect(at)
	first, firstOK := l.st.Rect(header.lineStart)
	if !ok || !firstOK {
		return
	}
	left := first.X + header.scrollX
	if caret.X < left+2 {
		l.setTableScroll(header, header.scrollX+caret.X-left-2)
	} else if right := left + header.viewport - 2; caret.X > right {
		l.setTableScroll(header, header.scrollX+caret.X-right)
	}
}

func (l *liveReader) reuseTableColumnWidths(header liveGridRow, natural []float32, available float32) []float32 {
	index := l.tableRowAt(header.line)
	if index < 0 {
		return nil
	}
	old := l.grid[index]
	if !old.header || old.lineStart != header.lineStart || old.rowCount != header.rowCount || old.columns != header.columns || old.viewport != available {
		return nil
	}
	for column, width := range natural {
		if width > max(old.columnWidths[column]+liveTableColumnSlack, old.naturalWidths[column]) {
			return nil
		}
	}
	return old.columnWidths
}

func liveTableColumnWidths(natural, least []float32, width float32) []float32 {
	n := len(natural)
	out := make([]float32, n)
	atLeast, wanted := float32(0), float32(0)
	for i := 0; i < n; i++ {
		least[i] = max(liveTableMinColumn, min(least[i], natural[i]))
		natural[i] = max(least[i], natural[i])
		atLeast += least[i]
		wanted += natural[i]
	}

	switch {
	case atLeast >= width:
		// 列宽保留可读下限，超出阅读宽度时在表格内滚动
		copy(out, least)
	case wanted <= width:
		extra := (width - wanted) / float32(n)
		for i := range out {
			out[i] = natural[i] + extra
		}
	default:
		low, high := float32(0), float32(1)
		for i := range natural {
			high = max(high, natural[i])
		}
		for range 24 {
			mid := (low + high) / 2
			sum := float32(0)
			for i := range natural {
				sum += max(least[i], min(natural[i], mid))
			}
			if sum > width {
				high = mid
			} else {
				low = mid
			}
		}
		sum := float32(0)
		for i := range out {
			out[i] = max(least[i], min(natural[i], low))
			sum += out[i]
		}
		if rest := width - sum; rest > 0 {
			for i := range out {
				room := natural[i] - out[i]
				if room <= 0 {
					continue
				}
				take := min(room, rest/float32(n-i))
				out[i] += take
				rest -= take
			}
		}
	}

	sum, before := float32(0), float32(0)
	for i, value := range out {
		sum += value
		to := float32(math.Round(float64(sum)))
		out[i], before = to-before, to
	}
	return out
}

func liveTableTextAlign(align parser.Align) s.Alignment {
	switch align {
	case parser.AlignCenter:
		return s.Center
	case parser.AlignRight:
		return s.End
	}
	return s.Start
}

func liveTableTextStyle(th *markdown.Theme, header bool) s.Attr {
	weight := s.Regular
	if header {
		weight = th.StrongWeight
	}
	return s.Of(
		s.Font(th.Font), s.FontSize(th.FontSize), s.FontWeight(weight),
		s.LineHeight(th.LineHeight), s.TextColor(th.Text), s.LetterSpacing(markdownLetterSpacing),
	)
}

func (cell *liveGridCell) layoutSource(c *ui.Context, source string, th *markdown.Theme, header bool, padX, padY, width float32) {
	spans := flattenRichPieces(cell.pieces, th)
	sources := flattenRichSources(cell.pieces)
	contentDrawsText := false
	for _, piece := range cell.pieces {
		contentDrawsText = contentDrawsText || piece.obj != nil
	}
	if !cell.empty {
		contentEnd := len(strings.TrimRight(source, " \t"))
		if contentEnd < len(source) {
			spans = append(spans, ui.Span{Text: source[contentEnd:]})
			for offset := contentEnd; offset < len(source); offset++ {
				sources = append(sources, cell.start+offset)
			}
		}
	}
	weight := s.Weight(0)
	if header {
		weight = th.StrongWeight
	}
	attrs := s.Of(
		s.Font(th.Font),
		s.FontSize(th.FontSize),
		s.FontWeight(weight),
		s.LineHeight(th.LineHeight),
		s.TextColor(th.Text),
		s.LetterSpacing(markdownLetterSpacing),
	)
	layout := ui.ShapeRichTextWith(spans, attrs, ui.TextShape{
		Width: width, Align: liveTableTextAlign(cell.align),
	})
	offsets := liveTableRichSourceOffsets(cell.start, source, spans, sources)
	if len(cell.pieces) > 0 {
		last := cell.pieces[len(cell.pieces)-1]
		if last.image != nil && len(source) == len(strings.TrimRight(source, " \t")) {
			offsets[len(offsets)-1] = last.image.End - cell.start
		}
	}
	cell.sourceBox = &editor.ReplacementText{
		Layout:           layout,
		Spans:            spans,
		SourceOffsets:    offsets,
		InsetX:           padX,
		InsetY:           padY,
		Color:            th.Text,
		ContentDrawsText: contentDrawsText,
	}
	cell.sourceCarets = liveTableCaretsFromLayout(cell.sourceBox)
}

func liveTableRichSourceOffsets(start int, source string, spans []ui.Span, sources []int) []int {
	runes := utf8.RuneCountInString(spansPlainText(spans))
	offsets := make([]int, runes+1)
	last := 0
	for i := range runes {
		if i < len(sources) {
			last = max(last, sources[i]-start)
		}
		offsets[i] = min(last, len(source))
	}
	offsets[runes] = offsets[max(0, runes-1)]
	if text := spansPlainText(spans); text != "" {
		if _, size := utf8.DecodeLastRuneInString(text); size > 0 {
			offsets[runes] = min(len(source), offsets[runes]+size)
		}
	}
	return offsets
}

func liveTableCaretsFromLayout(box *editor.ReplacementText) []liveTableCellCaret {
	layout := box.Layout
	carets := make([]liveTableCellCaret, 0, len(layout.Runes)+1)
	for i := range len(layout.Runes) + 1 {
		pos := ui.TextCaretPosition{Index: i}
		x, y, height := layout.CaretAt(pos)
		carets = append(carets, liveTableCellCaret{x: x, y: y, height: height, source: box.SourceOffsets[i]})
	}
	return carets
}

func (c liveGridCell) caretAt(x, y float32) int {
	if len(c.carets) == 0 {
		return c.start
	}
	line := -1
	for _, caret := range c.carets {
		if y >= caret.y && y < caret.y+caret.height {
			line = int(math.Round(float64(caret.y)))
			break
		}
	}
	if line < 0 {
		best := float32(math.MaxFloat32)
		for _, caret := range c.carets {
			center := caret.y + caret.height/2
			if distance := float32(math.Abs(float64(center - y))); distance < best {
				best = distance
				line = int(math.Round(float64(caret.y)))
			}
		}
	}
	bestX, best := float32(math.MaxFloat32), c.carets[0]
	for _, caret := range c.carets {
		if int(math.Round(float64(caret.y))) != line {
			continue
		}
		if distance := float32(math.Abs(float64(caret.x - x))); distance < bestX {
			bestX, best = distance, caret
		}
	}
	return c.start + best.source
}

func (l *liveReader) cellAt(at int) liveRange {
	for _, row := range l.grid {
		for _, cell := range row.cells {
			if cell.start <= at && at <= cell.end {
				return cell.liveRange
			}
		}
	}
	return liveRange{}
}

func (l *liveReader) tableReplacements(existing []editor.Replacement, active liveRange) []editor.Replacement {
	if len(l.grid) == 0 {
		return existing
	}
	replacements := make([]editor.Replacement, 0, len(existing)+len(l.grid)*4)
	for _, row := range l.grid {
		if len(row.cells) == 0 {
			continue
		}
		cursor := row.lineStart

		for _, cell := range row.cells {
			isActive := active == cell.liveRange && active != (liveRange{})
			background := liveTableCellBackground(row, cell, l.ctx.th)

			if isActive {
				if cursor < cell.start {
					replacements = append(replacements, editor.Replacement{Start: cursor, End: cell.start})
				}
				replacements = append(replacements, l.liveTableEditableCellReplacement(row, cell, background))
				cursor = cell.displayEnd
				continue
			}

			if cursor < cell.start {
				replacements = append(replacements, editor.Replacement{Start: cursor, End: cell.start})
			}
			replacements = append(replacements, l.liveTableCellReplacement(row, cell, background))
			cursor = cell.displayEnd
		}
		if cursor < row.lineEnd {
			replacements = append(replacements, editor.Replacement{Start: cursor, End: row.lineEnd})
		}
	}
	return append(replacements, existing...)
}

func (l *liveReader) liveTableEditableCellReplacement(row liveGridRow, cell liveGridCell, background func(*ui.Painter, ui.Rect, editor.Replacement)) editor.Replacement {
	if cell.sourceBox.ContentDrawsText {
		rep := l.liveTableCellReplacement(row, cell, background)
		rep.Editable = cell.sourceBox
		rep.MatchLayout = nil
		rep.ContentKey = "edit:" + rep.ContentKey
		return rep
	}
	role := ui.RoleCell
	if row.header {
		role = ui.RoleColumnHeader
	}
	return editor.Replacement{
		Start:       cell.start,
		End:         cell.displayEnd,
		Width:       cell.width,
		Label:       l10n.T("编辑表格单元格"),
		AccessWidth: cell.width,
		Editable:    cell.sourceBox,
		Background:  background,
		ContentKey:  fmt.Sprintf("ecell:%t:%.1f", row.header, cell.width),
		Content: func(el ui.Element, _ editor.Replacement) {
			el.Role(role).Label(l10n.T("编辑表格单元格")).Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText))
		},
	}
}

func (l *liveReader) liveTableCellReplacement(row liveGridRow, cell liveGridCell, background func(*ui.Painter, ui.Rect, editor.Replacement)) editor.Replacement {
	role := ui.RoleCell
	if row.header {
		role = ui.RoleColumnHeader
	}
	snap := l.st.Buffer.Snapshot()
	src := ""
	if cell.start >= 0 && cell.displayEnd >= cell.start && cell.displayEnd <= snap.Len() {
		src = snap.Slice(cell.start, cell.displayEnd)
	}
	refs := ""
	if l.ctx.refDefs != "" && strings.Contains(src, "[") {
		refs = l.ctx.refDefs
	}
	imgGen := uint64(0)
	for _, pc := range cell.pieces {
		if pc.image != nil {
			imgGen = l.mediaLoadGen
			break
		}
	}
	return editor.Replacement{
		Start:             cell.start,
		End:               cell.displayEnd,
		Width:             cell.width,
		Label:             l10n.T("编辑表格单元格"),
		AccessWidth:       cell.width,
		MatchLayout:       cell.sourceBox,
		Background:        background,
		KeepContentOnMove: true,
		ContentKey: fmt.Sprintf("cell:%t:%d:%.1f:%.1f:%.1f:%s:%.2f:%d:%s:%s",
			row.header, cell.align, cell.width, row.padX, row.padY,
			l.ctx.th.Font, l.ctx.th.FontSize, imgGen, refs, src),
		Content: func(el ui.Element, _ editor.Replacement) {
			el.Role(role).Label(l10n.T("编辑表格单元格")).Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(row.padY, row.padX),
				s.Cursor(s.CursorText),
			).Children(func() {
				textStyle := s.Of(liveTableTextStyle(l.ctx.th, row.header), s.Width(s.Fill), s.TextAlign(liveTableTextAlign(cell.align)))
				renderRichPieces(cell.pieces, textStyle, l.ctx)
			})
		},
	}
}

func liveTableCellBackground(row liveGridRow, cell liveGridCell, th *markdown.Theme) func(*ui.Painter, ui.Rect, editor.Replacement) {
	if !row.header {
		return nil
	}
	var radii [4]float32
	if cell.column == 0 {
		radii[0] = liveTableRadius
		if row.rowCount == 1 {
			radii[3] = liveTableRadius
		}
	}
	if cell.column == row.columns-1 {
		radii[1] = liveTableRadius
		if row.rowCount == 1 {
			radii[2] = liveTableRadius
		}
	}
	return func(p *ui.Painter, box ui.Rect, _ editor.Replacement) {
		box.W, box.H = cell.width, row.height
		p.FillRadii(box, radii, th.TableHeader)
	}
}

func (l *liveReader) addTableMargins(snap editor.Snapshot, blocks []editor.Block) []editor.Block {
	spacer := func(el ui.Element, _ editor.Block) {
		el.Style(s.Height(liveTableMargin))
	}
	for i := 0; i < len(l.grid); {
		header := l.grid[i]
		last := l.grid[i+header.rowCount-1]
		if above := l.tableTopMargin(header); above > 0 {
			blocks = append(blocks, editor.Block{Line: header.line, Above: true, Height: above, ContentKey: fmt.Sprintf("tbl-top:%.2f", above), Content: spacer})
		}
		if last.line+1 < snap.LineCount() {
			blocks = append(blocks, editor.Block{Line: last.line, Height: liveTableMargin, ContentKey: "tbl-bot", Content: spacer})
		}
		i += header.rowCount
	}
	return blocks
}

func (l *liveReader) drawTableBorders(p *ui.Painter, bounds ui.Rect) {
	first, last := l.st.VisibleLines()
	start := sort.Search(len(l.grid), func(i int) bool { return l.grid[i].line >= first })
	if start < len(l.grid) {
		start -= l.grid[start].index
	} else if l.tableMotion == nil || l.tableMotion.transition == nil {
		return
	}
	border := l.ctx.th.TableBorder
	snap := l.st.Buffer.Snapshot()
	selected, hasSelection := l.activeBlockSelection(snap)
	cellSel, _, hasCellSel := l.activeTableCellSelection(snap)
	p.Clip(bounds, 0, func() {
		animatedLine := l.drawTableMotion(p, bounds)
		for i := start; i < len(l.grid) && l.grid[i].line <= last; {
			header := l.grid[i]
			rows := l.grid[i : i+header.rowCount]
			i += len(rows)
			if header.line == animatedLine {
				continue
			}
			tail := rows[len(rows)-1]
			left, ok := l.tableLeft(header)
			if !ok {
				continue
			}
			top := l.tableRowY(header)
			bottom := l.tableRowY(tail) + tail.height
			box := ui.Rect{X: bounds.X + left, Y: bounds.Y + top, W: header.width, H: bottom - top}
			frame := box
			if header.maxScrollX() >= 1 {
				frame.X += header.scrollX
				frame.W = header.viewport
				p.Fill(liveTableScrollThumb(frame, header), border, 1.5)
			}
			hasThisCellSel := hasCellSel && cellSel.headerLine == header.line
			var selRect ui.Rect
			wholeCellSel := false
			if hasThisCellSel {
				r0, r1, c0, c1 := cellSel.bounds()
				selLeft := box.X
				for c := 0; c < c0; c++ {
					selLeft += header.columnWidths[c]
				}
				selW := float32(0)
				for c := c0; c <= c1; c++ {
					selW += header.columnWidths[c]
				}
				selTop := bounds.Y + l.tableRowY(rows[r0])
				selBottom := bounds.Y + l.tableRowY(rows[r1]) + rows[r1].height
				selRect = ui.Rect{X: selLeft, Y: selTop, W: selW, H: selBottom - selTop}
				wholeCellSel = r0 == 0 && r1 == header.rowCount-1 && c0 == 0 && c1 == header.columns-1
			}
			p.Border(frame, border, 1, liveTableRadius)
			if (hasSelection && selected.kind == liveSelectMarkdownTable && selected.blockStart == header.start) || wholeCellSel {
				p.Border(frame, l.ctx.th.Link, 2, liveTableRadius)
			}
			l.drawBlockInsertEdge(p, frame, header.start)
			p.Clip(frame, liveTableRadius, func() {
				if hasThisCellSel {
					p.Fill(selRect, l.ctx.th.Link.Alpha(0.18), 0)
				}
				x := box.X
				for _, w := range header.columnWidths[:len(header.columnWidths)-1] {
					x += w
					p.Fill(ui.Rect{X: x, Y: box.Y, W: 1, H: box.H}, border, 0)
				}
				firstVisible := sort.Search(len(rows), func(j int) bool { return rows[j].line >= first })
				for _, row := range rows[firstVisible : len(rows)-1] {
					if row.line > last {
						break
					}
					y := bounds.Y + l.lineY(row.line+1)
					p.Fill(ui.Rect{X: box.X, Y: y - 1, W: box.W, H: 1}, border, 0)
				}
				if hasThisCellSel && !wholeCellSel {
					p.Border(selRect, l.ctx.th.Link.Alpha(0.85), 1.5, 0)
				}
			})
		}
	})
}

func liveTableScrollThumb(frame ui.Rect, header liveGridRow) ui.Rect {
	width := max(float32(16), frame.W*frame.W/header.width)
	left := frame.X + (frame.W-width)*header.scrollX/header.maxScrollX()
	return ui.Rect{X: left, Y: frame.Y + frame.H + 2, W: width, H: 3}
}
