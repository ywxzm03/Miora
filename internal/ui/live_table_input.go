package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const liveTableDoubleDeleteWindow = 400 * time.Millisecond

type liveTableDeletePress struct {
	key     ui.Key
	head    int
	version uint64
	at      time.Time
}

type liveTableGoal struct {
	head    int
	version uint64
	x       float32
}

func (l *liveReader) tableRowAt(line int) int {
	i := sort.Search(len(l.grid), func(i int) bool { return l.grid[i].line >= line })
	if i < len(l.grid) && l.grid[i].line == line {
		return i
	}
	return -1
}

func (r liveGridRow) columnAt(at int) int {
	return min(len(r.cells)-1, sort.Search(len(r.cells), func(i int) bool { return at <= r.cells[i].end }))
}

func (l *liveReader) tableCompositionRange(start, end int) (int, int) {
	if len(l.grid) == 0 {
		return start, end
	}
	snap := l.st.Buffer.Snapshot()
	if start == 0 && end == snap.Len() {
		return start, end
	}
	if row := l.tableRowAt(snap.LineOf(start)); row >= 0 {
		cell := l.grid[row].cells[l.grid[row].columnAt(start)]
		start = min(cell.caretEnd(), max(start, cell.start))
		return start, min(cell.caretEnd(), max(start, end))
	}
	if row := l.tableRowAt(snap.LineOf(end)); row >= 0 {
		header := l.grid[row-l.grid[row].index]
		return start, max(start, snap.LineEnd(header.line-1))
	}
	return start, end
}

// tableInput handles cell navigation and edits whose source could include a table separator.
func (l *liveReader) tableInput(ev editor.InputEvent, previousDelete liveTableDeletePress) bool {
	if len(l.grid) == 0 || ev.Kind != editor.InputKeyDown && ev.Kind != editor.InputCommand && ev.Kind != editor.InputText {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	if sel := l.st.Selection(); sel.Anchor == sel.Head && len(l.st.Selections()) == 1 {
		if at, ok := l.clampTableCaret(snap, sel.Head); ok && at != sel.Head {
			l.st.Select(at, at)
		}
	}
	if l.tableRowShortcut(ev) {
		return true
	}
	cmd := l.st.InputCommand(ev)
	sel := l.st.Selection()
	vertical := cmd == editor.MoveUp || cmd == editor.MoveDown || cmd == editor.SelectUp || cmd == editor.SelectDown
	if !vertical {
		l.tableGoal = liveTableGoal{}
	}
	row := l.tableRowAt(snap.LineOf(sel.Head))
	anchorRow := l.tableRowAt(snap.LineOf(sel.Anchor))
	if len(l.st.Selections()) != 1 {
		return false
	}
	if l.navigateTable(snap, sel, row, cmd, ev.Mods) {
		return true
	}
	if cmd == editor.Copy {
		if sel.Anchor != sel.Head {
			if text, ok := l.copyTableSelection(snap, sel); ok {
				ui.Current().Clipboard().SetText(text)
				return true
			}
			return false
		}
		if row >= 0 {
			cell := l.grid[row].cells[l.grid[row].columnAt(sel.Head)]
			ui.Current().Clipboard().SetText(spansPlainText(flattenRichPieces(cell.pieces, l.ctx.th)))
			return true
		}
		return false
	}
	if l.st.ReadOnly {
		return false
	}
	if row < 0 && anchorRow < 0 {
		return l.keepTableSeparator(snap, sel, cmd)
	}
	if min(sel.Anchor, sel.Head) == 0 && max(sel.Anchor, sel.Head) == snap.Len() {
		return false
	}

	switch cmd {
	case editor.Newline:
		if ev.Mods == ui.Shift {
			return l.replaceTableSelection(sel, "<br>")
		}
		if row >= 0 {
			current := l.grid[row]
			if current.index+1 == current.rowCount {
				l.exitTableOnEnter(snap, current)
				return true
			}
		}
		return l.navigateTable(snap, sel, row, editor.MoveDown, 0)
	case editor.Paste:
		if text := ui.Current().Clipboard().Text(); text != "" {
			return l.replaceTableSelection(sel, tableCellText(text))
		}
		return true
	case editor.Cut:
		if sel.Anchor != sel.Head {
			ui.Current().Clipboard().SetText(l.st.SelectedText())
		}
		return l.replaceTableSelection(sel, "")
	case editor.Backspace, editor.Delete, editor.DeleteWordLeft, editor.DeleteWordRight,
		editor.DeleteSubwordLeft, editor.DeleteSubwordRight, editor.DeleteToLineStart, editor.DeleteToLineEnd:
		if sel.Anchor != sel.Head {
			return l.deleteTableSelection(sel)
		}
		if row >= 0 {
			gridRow := l.grid[row]
			column := gridRow.columnAt(sel.Head)
			cell := gridRow.cells[column]
			if (cmd == editor.Backspace || cmd == editor.Delete) && ev.Kind == editor.InputKeyDown &&
				(ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 && !ev.Repeat &&
				gridRow.header && column == 0 && cell.empty && sel.Head == cell.start && snap.Version() == l.version {
				if previousDelete.key == ev.Key && previousDelete.head == sel.Head &&
					previousDelete.version == snap.Version() && ev.Time.Sub(previousDelete.at) <= liveTableDoubleDeleteWindow {
					l.deleteWholeTable(snap, row)
				} else {
					l.tableDelete = liveTableDeletePress{key: ev.Key, head: sel.Head, version: snap.Version(), at: ev.Time}
				}
				return true
			}
			switch cmd {
			case editor.Backspace, editor.Delete:
				if cmd == editor.Backspace && (sel.Head <= cell.start || sel.Head > cell.end) ||
					cmd == editor.Delete && (sel.Head >= cell.caretEnd() || sel.Head < cell.start) {
					return true
				}
				start, end, _ := l.st.DeletionRange(ev)
				if from, to := cell.expandBreakDeletion(start, end); from != start || to != end {
					return l.deleteTableSelection(editor.Selection{Anchor: from, Head: to})
				}
				return false
			case editor.DeleteToLineStart:
				return l.deleteTableSelection(editor.Selection{Anchor: cell.start, Head: sel.Head})
			case editor.DeleteToLineEnd:
				return l.deleteTableSelection(editor.Selection{Anchor: sel.Head, Head: cell.end})
			default:
				move := deletionWordMove(cmd)
				l.st.Run(move)
				at := min(cell.caretEnd(), max(cell.start, l.st.Cursor()))
				return l.deleteTableSelection(editor.Selection{Anchor: at, Head: sel.Head})
			}
		}
	}
	if ev.Kind == editor.InputText {
		if strings.ContainsAny(ev.Text, "|\r\n") || sel.Anchor != sel.Head {
			return l.replaceTableSelection(sel, tableCellText(ev.Text))
		}
		if row >= 0 && strings.TrimRight(ev.Text, " \t") != ev.Text {
			gridRow := l.grid[row]
			cell := gridRow.cells[gridRow.columnAt(sel.Head)]
			if sel.Head == cell.end && cell.end < gridRow.lineEnd && snap.Slice(cell.end, cell.end+1) == "|" {
				return l.replaceTableSelection(sel, ev.Text)
			}
		}
	}
	return false
}

func (l *liveReader) exitTableOnEnter(snap editor.Snapshot, row liveGridRow) {
	next := row.line + 1
	if row.header {
		next++
	}
	// 在 Markdown 分隔行之后复用或创建一行，保留后续正文
	at, before, after := snap.Len(), "\n\n", ""
	if next < snap.LineCount() {
		before = "\n"
		if strings.Trim(snap.Line(next), " \t") != "" {
			at, after = snap.LineStart(next), "\n"
		} else if next+1 < snap.LineCount() {
			at, before = snap.LineStart(next+1), ""
			if strings.Trim(snap.Line(next+1), " \t") != "" {
				after = "\n"
			}
		}
	}
	if text := before + after; text != "" {
		l.st.ReplaceRange(at, at, text, at+len(before))
		return
	}
	l.st.Select(at, at)
}

func (l *liveReader) deleteTableSelection(sel editor.Selection) bool {
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	snap := l.st.Buffer.Snapshot()
	for _, edge := range []int{start, end} {
		if row := l.tableRowAt(snap.LineOf(edge)); row >= 0 {
			gridRow := l.grid[row]
			start, end = gridRow.cells[gridRow.columnAt(edge)].expandBreakDeletion(start, end)
		}
	}
	start, end = l.expandInlineDeletion(start, end)
	return l.replaceTableSelection(editor.Selection{Anchor: start, Head: end}, "")
}

func (cell liveGridCell) expandBreakDeletion(start, end int) (int, int) {
	if start == end {
		return start, end
	}
	for _, in := range cell.inlines {
		if in.Start < end && start < in.End && in.Kind == parser.HTML && richHTMLTagName(in.Text) == "br" {
			start, end = min(start, in.Start), max(end, in.End)
		}
	}
	return start, end
}

// keepTableSeparator leaves the blank line that keeps prose out of the table.
func (l *liveReader) keepTableSeparator(snap editor.Snapshot, sel editor.Selection, cmd editor.Command) bool {
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	switch cmd {
	case editor.Backspace, editor.DeleteToLineStart, editor.DeleteWordLeft, editor.DeleteSubwordLeft:
		if start == end && start > 0 && start == snap.LineStart(snap.LineOf(start)) {
			start--
		}
	case editor.Delete, editor.DeleteToLineEnd, editor.DeleteWordRight, editor.DeleteSubwordRight:
		if start == end && end < snap.Len() && end == snap.LineEnd(snap.LineOf(end)) {
			end++
		}
	default:
		return false
	}
	first, last := snap.LineOf(start), snap.LineOf(end)
	if first == last {
		return false
	}
	blank := func(line int) bool { return strings.Trim(snap.Line(line), " \t") == "" }
	if !blank(first) {
		return l.tableEndsAt(first) && start == snap.LineEnd(first) && end == snap.LineStart(first+1) &&
			blank(first+1) && first+2 < snap.LineCount() && !blank(first+2)
	}
	if !l.tableEndsAt(first-1) || strings.Trim(snap.Slice(end, snap.LineEnd(last)), " \t") == "" {
		return false
	}
	if snap.Slice(start, end) != "\n" {
		l.st.Select(start, end)
		l.st.Insert("\n")
	}
	return true
}

func (l *liveReader) tableEndsAt(line int) bool {
	_, ok := l.tableEndRowAt(line)
	return ok
}

func (l *liveReader) tableEndRowAt(line int) (int, bool) {
	if index := l.tableRowAt(line); index >= 0 {
		row := l.grid[index]
		if !row.header && row.index+1 == row.rowCount {
			return index, true
		}
		return 0, false
	}
	// A header-only table ends on its hidden delimiter line.
	if index := l.tableRowAt(line - 1); index >= 0 && l.grid[index].rowCount == 1 {
		return index, true
	}
	return 0, false
}

// clampTableCaret moves a caret in a table row out of the row's gaps:
// the pipes, the spaces around cells, and the line end.
func (l *liveReader) clampTableCaret(snap editor.Snapshot, head int) (int, bool) {
	row := l.tableRowAt(snap.LineOf(head))
	if row < 0 {
		return head, false
	}
	cells := l.grid[row].cells
	if len(cells) == 0 {
		return head, false
	}
	if head < cells[0].start {
		return cells[0].start, true
	}
	if last := cells[len(cells)-1].caretEnd(); head > last {
		return last, true
	}
	for i, cell := range cells {
		if head <= cell.caretEnd() {
			return head, false
		}
		if i+1 < len(cells) {
			next := cells[i+1]
			if head < next.start {
				if head-cell.caretEnd() <= next.start-head {
					return cell.caretEnd(), true
				}
				return next.start, true
			}
		}
	}
	return head, false
}

func (l *liveReader) navigateTable(snap editor.Snapshot, sel editor.Selection, row int, cmd editor.Command, mods ui.Modifiers) bool {
	extend := mods&ui.Shift != 0 && cmd != editor.Backtab
	head, line := sel.Head, snap.LineOf(sel.Head)
	col := 0
	if row >= 0 {
		col = l.grid[row].columnAt(head)
	}
	switch cmd {
	case editor.MoveUp, editor.MoveDown, editor.SelectUp, editor.SelectDown:
		direction := 1
		if cmd == editor.MoveUp || cmd == editor.SelectUp {
			direction = -1
		}
		if !extend && sel.Head != sel.Anchor {
			head = max(sel.Head, sel.Anchor)
			if direction < 0 {
				head = min(sel.Head, sel.Anchor)
			}
			line = snap.LineOf(head)
			row = l.tableRowAt(line)
			if row >= 0 {
				col = l.grid[row].columnAt(head)
			}
		}
		target, table := l.tableVertical(snap, head, line, row, col, direction)
		if !table {
			return false
		}
		l.selectTableCaret(sel, target, extend)
		return true
	case editor.MoveLineStart, editor.MoveLineEnd, editor.SelectLineStart, editor.SelectLineEnd:
		if row < 0 {
			return false
		}
		cell := l.grid[row].cells[col]
		at := cell.start
		if cmd == editor.MoveLineEnd || cmd == editor.SelectLineEnd {
			at = cell.caretEnd()
		}
		l.selectTableCaret(sel, at, extend)
		return true
	case editor.MoveLeft, editor.MoveRight, editor.SelectLeft, editor.SelectRight,
		editor.MoveWordLeft, editor.MoveWordRight, editor.SelectWordLeft, editor.SelectWordRight,
		editor.MoveSubwordLeft, editor.MoveSubwordRight, editor.SelectSubwordLeft, editor.SelectSubwordRight,
		editor.Tab, editor.Backtab:
	default:
		return false
	}
	tab := cmd == editor.Tab || cmd == editor.Backtab
	word := cmd == editor.MoveWordLeft || cmd == editor.MoveWordRight || cmd == editor.SelectWordLeft || cmd == editor.SelectWordRight ||
		cmd == editor.MoveSubwordLeft || cmd == editor.MoveSubwordRight || cmd == editor.SelectSubwordLeft || cmd == editor.SelectSubwordRight
	right := cmd == editor.MoveRight || cmd == editor.SelectRight || cmd == editor.MoveWordRight ||
		cmd == editor.SelectWordRight || cmd == editor.MoveSubwordRight || cmd == editor.SelectSubwordRight || cmd == editor.Tab
	direction := -1
	if right {
		direction = 1
	}
	if !tab && !extend && (cmd == editor.MoveLeft || cmd == editor.MoveRight) && sel.Anchor != head {
		return false
	}
	if row < 0 {
		if tab || right && head != snap.LineEnd(line) || !right && head != snap.LineStart(line) {
			return false
		}
		next := l.adjacentLiveLine(snap, line, direction)
		if nextRow := l.tableRowAt(next); nextRow >= 0 {
			l.selectTableCaret(sel, l.grid[nextRow].edge(right), extend)
			return true
		}
		return false
	}
	current := l.grid[row]
	cell := current.cells[col]
	if !tab {
		if head < cell.start || head > cell.end {
			at := cell.start
			if !right {
				at = cell.caretEnd()
			}
			l.selectTableCaret(sel, at, extend)
			return true
		}
		if right && head < cell.caretEnd() || !right && head > cell.start {
			if !word {
				return false
			}
			// Preserve the native word boundary, then clamp it to the cell.
			l.st.Run(cmd)
			l.selectTableCaret(sel, min(cell.caretEnd(), max(cell.start, l.st.Cursor())), extend)
			return true
		}
	}
	if !tab && !word && !extend {
		header := l.grid[row-current.index]
		tail := l.grid[row-current.index+header.rowCount-1]
		source := liveRange{header.start, tail.lineEnd}
		if cmd == editor.MoveLeft && current.index == 0 && col == 0 && head == cell.start {
			if liveBlockAtTop(snap, header.start) && l.enterBlockInsert(snap, true, header.lineStart, cell.start, source) {
				return true
			}
			if header.line > 0 && strings.TrimSpace(snap.Line(header.line-1)) == "" {
				at := snap.LineEnd(header.line - 1)
				l.st.Select(at, at)
				return true
			}
		}
		if cmd == editor.MoveRight && current.index+1 == current.rowCount && col == len(current.cells)-1 && head == cell.caretEnd() &&
			liveBlockAtBottom(snap, header.start, tail.lineEnd) {
			if l.enterBlockInsert(snap, false, tail.lineEnd, cell.caretEnd(), source) {
				return true
			}
		}
	}
	var at int
	if next := col + direction; 0 <= next && next < len(current.cells) {
		at = current.cells[next].start
		if !right && !tab {
			at = current.cells[next].caretEnd()
		}
	} else {
		next := l.adjacentLiveLine(snap, line, direction)
		switch i := l.tableRowAt(next); {
		case i >= 0:
			at = l.grid[i].edge(right)
			if tab && !right {
				at = l.grid[i].cells[len(l.grid[i].cells)-1].start
			}
		case next < 0 || next >= snap.LineCount():
			at = head
		case right:
			at = snap.LineStart(next)
		default:
			at = snap.LineEnd(next)
		}
	}
	l.selectTableCaret(sel, at, extend)
	return true
}

func (r liveGridRow) edge(first bool) int {
	if first {
		return r.cells[0].start
	}
	return r.cells[len(r.cells)-1].caretEnd()
}

func (l *liveReader) selectTableCaret(sel editor.Selection, at int, extend bool) {
	if extend {
		l.st.Select(sel.Anchor, at)
	} else {
		l.st.Select(at, at)
	}
}

// adjacentLiveLine skips layout-only rows, including the table's alignment row.
func (l *liveReader) adjacentLiveLine(snap editor.Snapshot, line, direction int) int {
	for n := line + direction; ; n += direction {
		if n < 0 || n >= snap.LineCount() {
			return n
		}
		if i := l.tableRowAt(n); i >= 0 {
			return n
		}
		if i := l.tableRowAt(n - 1); i >= 0 && l.grid[i].header {
			continue
		}
		if code, ok := l.codeAtLine(n); ok {
			if !code.body.contains(n) {
				continue
			}
		} else {
			separators := l.blankSeparators
			i := sort.SearchInts(separators, n)
			if i < len(separators) && separators[i] == n {
				continue
			}
		}
		return n
	}
}

func (l *liveReader) tableVertical(snap editor.Snapshot, head, line, row, col, direction int) (int, bool) {
	next := l.adjacentLiveLine(snap, line, direction)
	nextRow := l.tableRowAt(next)
	if row < 0 && nextRow < 0 {
		return 0, false
	}
	if row < 0 && nextRow >= 0 {
		if at, ok := l.tableCaretFromProse(snap, head, nextRow, direction); ok {
			return at, true
		}
	}
	x := float32(0)
	if row >= 0 {
		current := l.grid[row]
		cell := current.cells[col]
		caret := cell.caretForSource(head)
		x = caret.x
		if l.tableGoal.head == head && l.tableGoal.version == snap.Version() {
			x = l.tableGoal.x
		}
		if local, ok := cell.verticalCaret(caret, x, direction); ok {
			l.tableGoal = liveTableGoal{local, snap.Version(), x}
			return local, true
		}
	}
	if nextRow < 0 {
		if next < 0 || next >= snap.LineCount() {
			return head, true
		}
		if row >= 0 {
			current := l.grid[row]
			cell := current.cells[col]
			x := cell.caretForSource(head).x
			if l.tableGoal.head == head && l.tableGoal.version == snap.Version() {
				x = l.tableGoal.x
			}
			if first, ok := l.tableLeft(current); ok {
				left := float32(0)
				for i := 0; i < col; i++ {
					left += current.cells[i].width
				}
				if at, ok := l.caretAtLineX(snap, next, first+left+current.padX+x); ok {
					l.tableGoal = liveTableGoal{}
					return at, true
				}
			}
		}
		l.tableGoal = liveTableGoal{}
		start := snap.LineStart(next)
		if nav := l.headingNavigation(next); nav.TextStart > 0 {
			return start + nav.TextStart, true
		}
		return start, true
	}
	target := l.grid[nextRow]
	cell := target.cells[min(col, len(target.cells)-1)]
	y := float32(0)
	if direction < 0 && len(cell.carets) != 0 {
		y = cell.carets[len(cell.carets)-1].y
	}
	at := cell.caretAt(x, y)
	l.tableGoal = liveTableGoal{at, snap.Version(), x}
	return at, true
}

func (l *liveReader) tableCaretFromProse(snap editor.Snapshot, head, row, direction int) (int, bool) {
	prose, ok := l.st.Rect(head)
	if !ok || len(l.grid[row].cells) == 0 {
		return 0, false
	}
	first, ok := l.tableLeft(l.grid[row])
	if !ok {
		return 0, false
	}
	at := prose.X - first
	column, left := l.grid[row].cellAtX(at)
	cell := l.grid[row].cells[column]
	x := min(max(0, cell.width-2*l.grid[row].padX), max(0, at-left-l.grid[row].padX))
	y := float32(0)
	if direction < 0 && len(cell.carets) != 0 {
		y = cell.carets[len(cell.carets)-1].y
	}
	local := cell.caretAt(x, y)
	l.tableGoal = liveTableGoal{local, snap.Version(), x}
	return local, true
}

func (l *liveReader) caretAtLineX(snap editor.Snapshot, line int, x float32) (int, bool) {
	start, end := snap.LineStart(line), snap.LineEnd(line)
	rect, ok := l.st.Rect(start)
	if !ok {
		return 0, false
	}
	if at, ok := l.st.OffsetAt(ui.Point{X: x, Y: rect.Y + rect.H/2}); ok && at >= start && at <= end {
		if nav := l.headingNavigation(line); nav.TextStart > 0 {
			at = max(at, start+nav.TextStart)
		}
		return at, true
	}
	if end > start {
		if last, ok := l.st.Rect(end); ok && x >= last.X {
			return end, true
		}
	}
	return 0, false
}

func (r liveGridRow) cellAtX(x float32) (int, float32) {
	left := float32(0)
	for column, cell := range r.cells {
		right := left + cell.width
		if x < right || column == len(r.cells)-1 {
			return column, left
		}
		left = right
	}
	return len(r.cells) - 1, left
}

func (c liveGridCell) caretForSource(at int) liveTableCellCaret {
	var nearest liveTableCellCaret
	diff := c.end - c.start + 1
	for _, candidate := range c.carets {
		d := candidate.source - (at - c.start)
		if d < 0 {
			d = -d
		}
		if d < diff {
			diff, nearest = d, candidate
		}
	}
	return nearest
}

func (c liveGridCell) verticalCaret(caret liveTableCellCaret, x float32, direction int) (int, bool) {
	y, found := float32(0), false
	for _, candidate := range c.carets {
		delta := (candidate.y - caret.y) * float32(direction)
		if delta > 0 && (!found || delta < (y-caret.y)*float32(direction)) {
			y, found = candidate.y, true
		}
	}
	if !found {
		return 0, false
	}
	return c.caretAt(x, y), true
}

// replaceTableSelection edits the selected cell text in one undo step, retaining the intervening Markdown.
func (l *liveReader) replaceTableSelection(sel editor.Selection, text string) bool {
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	snap := l.st.Buffer.Snapshot()
	var out strings.Builder
	cursor, caret := start, -1
	for _, row := range l.grid {
		if row.lineEnd < start || row.lineStart > end {
			continue
		}
		for _, cell := range row.cells {
			from, to := max(cell.start, start), min(cell.end, end)
			if from > to {
				continue
			}
			out.WriteString(snap.Slice(cursor, from))
			insert := caret < 0
			if insert {
				out.WriteString(text)
				caret = start + out.Len()
				if strings.TrimRight(text, " \t") != text && to == cell.end &&
					to < row.lineEnd && snap.Slice(to, to+1) == "|" {
					out.WriteByte(' ')
				}
			}
			if from < to && from == cell.start && to == cell.end &&
				(!insert || text == "") &&
				from > row.lineStart && to < row.lineEnd &&
				snap.Slice(from-1, from) == "|" && snap.Slice(to, to+1) == "|" {
				out.WriteByte(' ')
			}
			cursor = to
		}
	}
	if caret < 0 {
		return true
	}
	out.WriteString(snap.Slice(cursor, end))
	replacement := out.String()
	if snap.Slice(start, end) != replacement {
		l.st.Select(start, end)
		if replacement == "" {
			l.st.Run(editor.Delete)
		} else {
			l.st.Insert(replacement)
		}
	}
	l.st.Select(caret, caret)
	return true
}

func deletionWordMove(cmd editor.Command) editor.Command {
	switch cmd {
	case editor.DeleteWordLeft:
		return editor.MoveWordLeft
	case editor.DeleteWordRight:
		return editor.MoveWordRight
	case editor.DeleteSubwordLeft:
		return editor.MoveSubwordLeft
	default:
		return editor.MoveSubwordRight
	}
}

func tableCellText(text string) string {
	var out strings.Builder
	backslashes := 0
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch r {
		case '\r', '\n':
			out.WriteString("<br>")
		case '|':
			if backslashes%2 == 0 {
				out.WriteByte('\\')
			}
			out.WriteByte('|')
		case '\\':
			out.WriteRune(r)
			backslashes++
			continue
		default:
			out.WriteRune(r)
		}
		backslashes = 0
	}
	return out.String()
}
