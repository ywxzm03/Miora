package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

func (l *liveReader) insertTableRow(snap editor.Snapshot, row liveGridRow, column int, above bool) {
	index := row.index
	if !above {
		index++
	}
	l.planTableMotion(row, index, -1, 1)
	empty := emptyLiveTableRow(row.columns)
	caret := 1 + 2*column
	if row.header {
		delimiter := row.line + 1
		prefix := snap.Slice(snap.LineStart(delimiter), liveTableDelimiterStart(snap, delimiter))
		if above {
			// The delimiter stays below the new header and above the old header's cells.
			text := empty + "\n" + snap.Line(delimiter) + "\n" + prefix + snap.Slice(row.start, row.end)
			caret += row.start
			l.st.ReplaceRange(row.start, snap.LineEnd(delimiter), text, caret)
		} else {
			at := snap.LineEnd(delimiter)
			caret += at + 1 + len(prefix)
			l.st.ReplaceRange(at, at, "\n"+prefix+empty, caret)
		}
	} else {
		prefix := snap.Slice(row.lineStart, row.start)
		at, text := row.lineEnd, "\n"+prefix+empty
		if above {
			at, text = row.lineStart, prefix+empty+"\n"
		} else {
			caret++
		}
		caret += at + len(prefix)
		l.st.ReplaceRange(at, at, text, caret)
	}
}

func (l *liveReader) markdownTableLineRange(headerIndex int) (firstLine, lastLine int) {
	header := l.grid[headerIndex]
	tail := l.grid[headerIndex+header.rowCount-1]
	return header.line, max(header.line+1, tail.line)
}

// markdownTableSource returns standalone Markdown for the table containing rowIndex,
// stripping any enclosing blockquote prefix or common indentation.
func (l *liveReader) markdownTableSource(snap editor.Snapshot, rowIndex int) string {
	headerIndex := rowIndex - l.grid[rowIndex].index
	firstLine, lastLine := l.markdownTableLineRange(headerIndex)
	quote, quoted := l.projection.quoteAt(firstLine)
	lines := make([]string, 0, lastLine-firstLine+1)
	minIndent := -1
	for line := firstLine; line <= lastLine; line++ {
		text := snap.Line(line)
		if quoted {
			if prefix, _, _, ok := quoteLinePrefixLimit(text, quote.depth); ok {
				text = text[len(prefix):]
			}
		}
		if strings.TrimSpace(text) != "" {
			indent := len(text) - len(strings.TrimLeft(text, " \t"))
			if minIndent < 0 || indent < minIndent {
				minIndent = indent
			}
		}
		lines = append(lines, text)
	}
	if minIndent > 0 {
		for i, text := range lines {
			if len(text) >= minIndent {
				lines[i] = text[minIndent:]
			}
		}
	}
	return strings.Join(lines, "\n")
}

// wholeTableSelection expands selection bounds that span a table's visible cells
// so hidden outer pipes and delimiter lines are included.
func (l *liveReader) wholeTableSelection(snap editor.Snapshot, start, end int) (expandedStart, expandedEnd, singleHeader int, changed bool) {
	expandedStart, expandedEnd, singleHeader = start, end, -1
	for h := 0; h < len(l.grid); {
		header := l.grid[h]
		tail := l.grid[h+header.rowCount-1]
		next := h + header.rowCount
		if len(header.cells) == 0 || len(tail.cells) == 0 {
			h = next
			continue
		}
		firstCellStart := header.cells[0].start
		lastCellEnd := tail.cells[len(tail.cells)-1].caretEnd()
		firstLine, lastLine := l.markdownTableLineRange(h)
		tableStart, tableEnd := snap.LineStart(firstLine), snap.LineEnd(lastLine)
		if start <= firstCellStart && end >= lastCellEnd {
			if start >= tableStart && end <= tableEnd {
				return tableStart, tableEnd, h, true
			}
			if start > tableStart {
				expandedStart = min(expandedStart, tableStart)
			}
			if end < tableEnd {
				expandedEnd = max(expandedEnd, tableEnd)
			}
		}
		h = next
	}
	return expandedStart, expandedEnd, -1, expandedStart != start || expandedEnd != end
}

func (l *liveReader) copyTableSelection(snap editor.Snapshot, sel editor.Selection) (string, bool) {
	if sel.Anchor == sel.Head {
		return "", false
	}
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	expandedStart, expandedEnd, singleHeader, ok := l.wholeTableSelection(snap, start, end)
	if !ok {
		return "", false
	}
	if singleHeader >= 0 {
		return l.markdownTableSource(snap, singleHeader), true
	}
	return snap.Slice(expandedStart, expandedEnd), true
}

func standaloneTableText(raw string) (string, bool) {
	text := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	text = strings.Trim(text, "\n")
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", false
	}
	if strings.Contains(text, "|") && strings.Contains(text, "\n") {
		d := parser.New(mdxmd.PreviewExtensions)
		d.Set(text)
		if d.Len() > 1 {
			blk := d.Block(1)
			if blk.Kind == parser.Table && blk.Next == d.Len() {
				return text, true
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "<table") {
		d := parser.New(mdxmd.PreviewExtensions)
		d.Set(text)
		if d.Len() > 1 {
			blk := d.Block(1)
			if blk.Kind == parser.HTMLBlock && blk.Next == d.Len() {
				if _, ok := mdxmd.ParseHTMLTable(trimmed); ok {
					return text, true
				}
			}
		}
	}
	return "", false
}

func blockPastePrefix(before string) string {
	trimmed := strings.TrimRight(before, " \t")
	if strings.Trim(trimmed, "\n") == "" {
		return ""
	}
	newlines := 0
	for i := len(trimmed) - 1; i >= 0 && trimmed[i] == '\n'; i-- {
		newlines++
		if newlines == 2 {
			return ""
		}
	}
	return strings.Repeat("\n", 2-newlines)
}

func blockPasteSuffix(after string) string {
	trimmed := strings.TrimLeft(after, " \t")
	if strings.Trim(trimmed, "\n") == "" {
		return ""
	}
	newlines := 0
	for i := 0; i < len(trimmed) && trimmed[i] == '\n'; i++ {
		newlines++
		if newlines == 2 {
			return ""
		}
	}
	return strings.Repeat("\n", 2-newlines)
}

// pasteTable ensures a pasted Markdown or HTML table gets clean block separation
// so it always renders as a table in Miora.
func (l *liveReader) pasteTable(ev editor.InputEvent) bool {
	if l.st.ReadOnly || !l.ready || len(l.st.Selections()) != 1 || l.st.InputCommand(ev) != editor.Paste {
		return false
	}
	table, ok := standaloneTableText(ui.Current().Clipboard().Text())
	if !ok {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if l.inCode(start) || l.inCode(end) {
		return false
	}
	startRow, endRow := l.tableRowAt(snap.LineOf(start)), l.tableRowAt(snap.LineOf(end))
	if start != end {
		if expStart, expEnd, singleHeader, whole := l.wholeTableSelection(snap, start, end); whole && singleHeader >= 0 {
			start, end = expStart, expEnd
			startRow, endRow = -1, -1
		}
	}
	if startRow >= 0 || endRow >= 0 {
		return false
	}
	if start == end {
		line := snap.LineOf(start)
		if prefix, _, content, quoted := quoteLinePrefix(snap.Line(line)); quoted && strings.TrimSpace(content) == "" {
			lineStart, lineEnd := snap.LineStart(line), snap.LineEnd(line)
			quotePrefix := strings.TrimRight(prefix, " \t") + " "
			quotedTable := quotePrefix + strings.ReplaceAll(table, "\n", "\n"+quotePrefix)
			var lead string
			if line > 0 {
				if _, prevContent, prevQuoted := quoteLineContent(snap.Line(line - 1)); prevQuoted && strings.TrimSpace(prevContent) != "" {
					lead = strings.TrimRight(prefix, " \t") + "\n"
				}
			}
			var trail string
			if line+1 < snap.LineCount() {
				if _, nextContent, nextQuoted := quoteLineContent(snap.Line(line + 1)); nextQuoted && strings.TrimSpace(nextContent) != "" {
					trail = "\n" + strings.TrimRight(prefix, " \t")
				}
			}
			inserted := lead + quotedTable + trail
			caret := lineStart + len(lead) + len(quotedTable)
			return l.st.ReplaceRange(lineStart, lineEnd, inserted, caret)
		}
		if strings.TrimSpace(snap.Line(line)) == "" {
			start, end = snap.LineStart(line), snap.LineEnd(line)
		}
	}
	prefix := blockPastePrefix(snap.Slice(0, start))
	suffix := blockPasteSuffix(snap.Slice(end, snap.Len()))
	inserted := prefix + table + suffix
	caret := start + len(prefix) + len(table)
	return l.st.ReplaceRange(start, end, inserted, caret)
}

func (l *liveReader) deleteWholeTable(snap editor.Snapshot, rowIndex int) {
	headerIndex := rowIndex - l.grid[rowIndex].index
	header := l.grid[headerIndex]
	tail := l.grid[headerIndex+header.rowCount-1]
	nextLine := max(header.line+1, tail.line) + 1
	l.deleteBlockLines(snap, header.line, nextLine, func(after, landing int) {
		l.planWholeTableMotion(header, after, landing)
	})
}

func (l *liveReader) editTableColumn(snap editor.Snapshot, rowIndex, column int, insert bool) {
	row := l.grid[rowIndex]
	direction := -1
	if insert {
		direction = 1
	}
	l.planTableMotion(row, -1, column, direction)
	headerIndex := rowIndex - row.index
	header := l.grid[headerIndex]
	columns := row.columns - 1
	if insert {
		columns = row.columns + 1
	}
	var edits []editor.Edit
	var caret, delta int
	editLine := func(start, end int, delimiter, selected bool) {
		fields := liveTableFields(snap.Slice(start, end), row.columns)
		if insert {
			value := ""
			if delimiter {
				value = "---"
			}
			fields = slices.Insert(fields, column, value)
		} else {
			fields = slices.Delete(fields, column, column+1)
		}
		text, at := formatLiveTableFields(fields, min(column, columns-1))
		if selected {
			caret = start + delta + at
		}
		delta += len(text) - (end - start)
		edits = append(edits, editor.Edit{Start: start, End: end, Text: text})
	}
	editLine(header.start, header.end, false, row.header)
	delimiter := header.line + 1
	editLine(liveTableDelimiterStart(snap, delimiter), snap.LineEnd(delimiter), true, false)
	for index := headerIndex + 1; index < headerIndex+row.rowCount; index++ {
		body := l.grid[index]
		editLine(body.start, body.end, false, index == rowIndex)
	}
	l.st.ApplyEdits(edits, caret, caret)
}

func (l *liveReader) alignTableColumn(snap editor.Snapshot, rowIndex, column int, align parser.Align) {
	row := l.grid[rowIndex]
	header := l.grid[rowIndex-row.index]
	line := header.line + 1
	start, end := liveTableDelimiterStart(snap, line), snap.LineEnd(line)
	fields := strings.Split(snap.Slice(start, end), "|")
	caret := row.cells[min(column, len(row.cells)-1)].start
	if fields[0] == "" {
		column++
	}
	if column >= len(fields) {
		return
	}
	marker := strings.Trim(fields[column], " \t")
	value := strings.Trim(marker, ":")
	if align == parser.AlignLeft || align == parser.AlignCenter {
		value = ":" + value
	}
	if align == parser.AlignRight || align == parser.AlignCenter {
		value += ":"
	}
	if marker != value {
		l.planTableMotion(row, -1, -1, 0)
		fields[column] = strings.Replace(fields[column], marker, value, 1)
		text := strings.Join(fields, "|")
		if !row.header {
			caret += len(text) - (end - start)
		}
		l.st.ReplaceRange(start, end, text, caret)
		return
	}
	l.st.Select(caret, caret)
}

func liveTableDelimiterStart(snap editor.Snapshot, line int) int {
	text := snap.Line(line)
	if _, _, content, ok := quoteLinePrefix(text); ok {
		text = content
	}
	return snap.LineEnd(line) - len(strings.TrimLeft(text, " \t"))
}

// Keep escaped separators and any source cells beyond the visible columns.
func liveTableFields(source string, columns int) []string {
	source = strings.TrimPrefix(strings.Trim(source, " \t"), "|")
	fields := make([]string, 0, columns)
	start := 0
	for index := 0; index < len(source); index++ {
		if source[index] == '|' && (index == 0 || source[index-1] != '\\') {
			fields = append(fields, strings.Trim(source[start:index], " \t"))
			start = index + 1
		}
	}
	if start < len(source) {
		fields = append(fields, strings.Trim(source[start:], " \t"))
	}
	for len(fields) < columns {
		fields = append(fields, "")
	}
	return fields
}

func formatLiveTableFields(fields []string, column int) (string, int) {
	var text strings.Builder
	var caret int
	text.WriteByte('|')
	for index, value := range fields {
		if index == column {
			caret = text.Len()
			if value != "" {
				caret++
			}
		}
		text.WriteByte(' ')
		if value != "" {
			text.WriteString(value)
			text.WriteByte(' ')
		}
		text.WriteByte('|')
	}
	return text.String(), caret
}
