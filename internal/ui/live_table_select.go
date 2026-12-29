package ui

import (
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

type liveTableCellSelection struct {
	active     bool
	dragging   bool
	version    uint64
	headerLine int
	pressX     float32
	pressY     float32
	anchorRow  int
	anchorCol  int
	headRow    int
	headCol    int
}

type liveTableCellHit struct {
	headerIndex int
	rowIdx      int
	colIdx      int
	hitText     bool
}

func (s liveTableCellSelection) bounds() (r0, r1, c0, c1 int) {
	return min(s.anchorRow, s.headRow), max(s.anchorRow, s.headRow),
		min(s.anchorCol, s.headCol), max(s.anchorCol, s.headCol)
}

func (l *liveReader) activeTableCellSelection(snap editor.Snapshot) (liveTableCellSelection, int, bool) {
	sel := l.tableCellSel
	if !sel.active || sel.version != snap.Version() || !l.ready || snap.Version() != l.version {
		return liveTableCellSelection{}, -1, false
	}
	headerIndex := l.tableRowAt(sel.headerLine)
	if headerIndex < 0 || !l.grid[headerIndex].header {
		return liveTableCellSelection{}, -1, false
	}
	header := l.grid[headerIndex]
	r0, r1, c0, c1 := sel.bounds()
	if r0 < 0 || r1 >= header.rowCount || c0 < 0 || c1 >= header.columns {
		return liveTableCellSelection{}, -1, false
	}
	return sel, headerIndex, true
}

func (l *liveReader) setTableCellSelection(next liveTableCellSelection) {
	if l.tableCellSel == next {
		return
	}
	wasActive := l.tableCellSel.active
	l.tableCellSel = next
	if (wasActive || next.active) && l.blockSelectionGen != nil {
		l.blockSelectionGen.Update(func(gen uint64) uint64 { return gen + 1 })
	}
	if wasActive || next.active {
		l.st.Refresh()
	}
}

func (l *liveReader) clearTableCellSelection() {
	l.setTableCellSelection(liveTableCellSelection{})
}

func (l *liveReader) tableCellHitAt(x, y float32) (liveTableCellHit, bool) {
	for index, row := range l.grid {
		if len(row.cells) == 0 {
			continue
		}
		headerIndex := index - row.index
		if headerIndex < 0 || headerIndex >= len(l.grid) {
			continue
		}
		header := l.grid[headerIndex]
		left, ok := l.tableLeft(header)
		if !ok {
			continue
		}
		top := l.tableRowY(row)
		if y < top || y >= top+row.height {
			continue
		}
		if header.maxScrollX() >= 1 {
			clipLeft := left + header.scrollX
			if x < clipLeft || x >= clipLeft+header.viewport {
				continue
			}
		}
		if x < left {
			continue
		}
		colLeft := left
		for col, w := range header.columnWidths {
			if x < colLeft+w {
				hitText := false
				if col < len(row.cells) {
					hitText = cellPointHitsText(row.cells[col], x-colLeft, y-top)
				}
				return liveTableCellHit{
					headerIndex: headerIndex,
					rowIdx:      row.index,
					colIdx:      col,
					hitText:     hitText,
				}, true
			}
			colLeft += w
		}
	}
	return liveTableCellHit{}, false
}

func cellPointHitsText(cell liveGridCell, localX, localY float32) bool {
	if cell.empty || cell.sourceBox == nil || len(cell.sourceBox.Layout.Runes) == 0 {
		return false
	}
	lx := localX - cell.sourceBox.InsetX
	ly := localY - cell.sourceBox.InsetY
	const slop float32 = 2
	for _, rc := range cell.sourceBox.Layout.Selection(0, len(cell.sourceBox.Layout.Runes)) {
		if lx >= rc.X-slop && lx <= rc.X+rc.W+slop && ly >= rc.Y-slop && ly <= rc.Y+rc.H+slop {
			return true
		}
	}
	return false
}

func (l *liveReader) tableCellNearest(headerIndex int, x, y float32) (rowIdx, colIdx int) {
	header := l.grid[headerIndex]
	rows := l.grid[headerIndex : headerIndex+header.rowCount]
	rowIdx = len(rows) - 1
	for i, row := range rows {
		top := l.tableRowY(row)
		if y < top+row.height {
			rowIdx = i
			break
		}
	}
	left, ok := l.tableLeft(header)
	if !ok {
		return rowIdx, 0
	}
	colIdx = len(header.columnWidths) - 1
	colLeft := left
	for col, w := range header.columnWidths {
		if x < colLeft+w {
			colIdx = col
			break
		}
		colLeft += w
	}
	return rowIdx, colIdx
}

func (l *liveReader) focusTableCellAt(headerLine, rowIdx, colIdx int, x, y float32) {
	headerIndex := l.tableRowAt(headerLine)
	if headerIndex < 0 || !l.grid[headerIndex].header {
		return
	}
	header := l.grid[headerIndex]
	if rowIdx < 0 || rowIdx >= header.rowCount {
		return
	}
	row := l.grid[headerIndex+rowIdx]
	if colIdx >= len(row.cells) {
		l.materializeMissingTableCell(row, colIdx)
		return
	}
	cell := row.cells[colIdx]
	if cell.empty && cell.displayEnd == cell.start {
		l.materializeMissingTableCell(row, colIdx)
		return
	}
	left, ok := l.tableLeft(header)
	if !ok {
		l.st.Select(cell.start, cell.start)
		return
	}
	for c := 0; c < colIdx && c < len(header.columnWidths); c++ {
		left += header.columnWidths[c]
	}
	top := l.tableRowY(row)
	at := cell.caretAt(x-left-row.padX, y-top-row.padY)
	l.st.Select(at, at)
	if l.focusEditor != nil {
		l.focusEditor()
	}
}

func (l *liveReader) tableCellSelectionCopyText(snap editor.Snapshot, sel liveTableCellSelection, headerIndex int) string {
	header := l.grid[headerIndex]
	r0, r1, c0, c1 := sel.bounds()
	if r0 == r1 && c0 == c1 {
		row := l.grid[headerIndex+r0]
		if c0 < len(row.cells) {
			return spansPlainText(flattenRichPieces(row.cells[c0].pieces, l.ctx.th))
		}
		return ""
	}
	if r0 == 0 && r1 == header.rowCount-1 && c0 == 0 && c1 == header.columns-1 {
		return l.markdownTableSource(snap, headerIndex)
	}
	delimLine := header.line + 1
	delimRaw := snap.Slice(liveTableDelimiterStart(snap, delimLine), snap.LineEnd(delimLine))
	delimFields := liveTableFields(delimRaw, header.columns)
	subDelim := make([]string, 0, c1-c0+1)
	for c := c0; c <= c1; c++ {
		marker := "---"
		if c < len(delimFields) && strings.TrimSpace(delimFields[c]) != "" {
			marker = strings.TrimSpace(delimFields[c])
		}
		subDelim = append(subDelim, marker)
	}

	rowText := func(rowIndex int) string {
		row := l.grid[rowIndex]
		fields := liveTableFields(snap.Slice(row.start, row.end), header.columns)
		sub := make([]string, 0, c1-c0+1)
		for c := c0; c <= c1; c++ {
			if c < len(fields) {
				sub = append(sub, fields[c])
			} else {
				sub = append(sub, "")
			}
		}
		formatted, _ := formatLiveTableFields(sub, -1)
		return formatted
	}

	lines := make([]string, 0, (r1-r0)+2)
	lines = append(lines, rowText(headerIndex+r0))
	delimFormatted, _ := formatLiveTableFields(subDelim, -1)
	lines = append(lines, delimFormatted)
	for r := r0 + 1; r <= r1; r++ {
		lines = append(lines, rowText(headerIndex+r))
	}
	return strings.Join(lines, "\n")
}

// tableCellSelectInput handles cell-grid block selection started from non-text
// areas inside a table, while leaving text-started drags to character selection.
func (l *liveReader) tableCellSelectInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputScroll {
		return false
	}
	if ev.Kind == editor.InputPointerMove {
		if !l.tableCellSel.dragging {
			return false
		}
		snap := l.st.Buffer.Snapshot()
		if snap.Version() != l.tableCellSel.version {
			l.clearTableCellSelection()
			return false
		}
		headerIndex := l.tableRowAt(l.tableCellSel.headerLine)
		if headerIndex < 0 || !l.grid[headerIndex].header {
			l.clearTableCellSelection()
			return false
		}
		next := l.tableCellSel
		if !next.active {
			dx, dy := ev.X-next.pressX, ev.Y-next.pressY
			if dx*dx+dy*dy < liveBlockDragSlop*liveBlockDragSlop {
				return true
			}
			next.active = true
			if cur := l.st.Selection(); cur.Anchor != cur.Head {
				l.st.Select(cur.Head, cur.Head)
			}
		}
		next.headRow, next.headCol = l.tableCellNearest(headerIndex, ev.X, ev.Y)
		l.setTableCellSelection(next)
		return true
	}
	if ev.Kind == editor.InputPointerUp {
		if !l.tableCellSel.dragging {
			return false
		}
		sel := l.tableCellSel
		if ev.Canceled {
			l.clearTableCellSelection()
			return true
		}
		if sel.active {
			sel.dragging = false
			l.setTableCellSelection(sel)
			return true
		}
		l.clearTableCellSelection()
		l.focusTableCellAt(sel.headerLine, sel.anchorRow, sel.anchorCol, ev.X, ev.Y)
		return true
	}
	if ev.Kind == editor.InputPointerDown {
		l.clearTableCellSelection()
		if ev.Button != 0 || ev.Clicks != 1 || ev.Mods != 0 || len(l.grid) == 0 {
			return false
		}
		hit, ok := l.tableCellHitAt(ev.X, ev.Y)
		if !ok || hit.hitText {
			return false
		}
		l.setTableCellSelection(liveTableCellSelection{
			dragging:   true,
			version:    l.st.Buffer.Version(),
			headerLine: l.grid[hit.headerIndex].line,
			pressX:     ev.X,
			pressY:     ev.Y,
			anchorRow:  hit.rowIdx,
			anchorCol:  hit.colIdx,
			headRow:    hit.rowIdx,
			headCol:    hit.colIdx,
		})
		return true
	}

	snap := l.st.Buffer.Snapshot()
	sel, headerIndex, active := l.activeTableCellSelection(snap)
	if !active {
		if l.tableCellSel.active {
			l.clearTableCellSelection()
		}
		return false
	}

	cmd := l.st.InputCommand(ev)
	if cmd == editor.Copy {
		ui.Current().Clipboard().SetText(l.tableCellSelectionCopyText(snap, sel, headerIndex))
		return true
	}
	if cmd == editor.Cancel || (ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEscape && ev.Mods == 0) {
		l.clearTableCellSelection()
		return true
	}
	if bottomDeleteEvent(l.st, ev) {
		header := l.grid[headerIndex]
		r0, r1, c0, c1 := sel.bounds()
		if !l.st.ReadOnly && r0 == 0 && r1 == header.rowCount-1 && c0 == 0 && c1 == header.columns-1 {
			l.clearTableCellSelection()
			l.deleteWholeTable(snap, headerIndex)
		}
		return true
	}
	if cmd == editor.Undo || cmd == editor.Redo {
		l.clearTableCellSelection()
		return false
	}
	return true
}
