package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui/markdown/parser"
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
			l.st.Buffer.Edit(editor.Edit{Start: row.start, End: snap.LineEnd(delimiter), Text: text})
			caret += row.start
		} else {
			at := snap.LineEnd(delimiter)
			l.st.Buffer.Edit(editor.Edit{Start: at, End: at, Text: "\n" + prefix + empty})
			caret += at + 1 + len(prefix)
		}
	} else {
		prefix := snap.Slice(row.lineStart, row.start)
		at, text := row.lineEnd, "\n"+prefix+empty
		if above {
			at, text = row.lineStart, prefix+empty+"\n"
		} else {
			caret++
		}
		l.st.Buffer.Edit(editor.Edit{Start: at, End: at, Text: text})
		caret += at + len(prefix)
	}
	l.st.Select(caret, caret)
}

func (l *liveReader) deleteWholeTable(snap editor.Snapshot, rowIndex int) {
	headerIndex := rowIndex - l.grid[rowIndex].index
	header := l.grid[headerIndex]
	tail := l.grid[headerIndex+header.rowCount-1]
	nextLine := max(header.line+1, tail.line) + 1
	l.deleteTableLines(snap, header.line, nextLine, func(after int) { l.planWholeTableMotion(header, after) })
}

func (l *liveReader) deleteTableLines(snap editor.Snapshot, first, nextLine int, animate func(int)) {
	if nextLine < snap.LineCount()-1 && snap.Line(nextLine) == "" && (first == 0 || snap.Line(first-1) == "") {
		nextLine++
	}
	caret := 0
	for line := first - 1; line >= 0; line-- {
		if strings.Trim(snap.Line(line), " \t") != "" {
			caret = snap.LineEnd(line)
			break
		}
	}
	if animate != nil {
		animate(nextLine)
	}
	l.st.Buffer.Edit(editor.Edit{Start: snap.LineStart(first), End: snap.LineStart(nextLine)})
	l.st.Select(caret, caret)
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
	l.st.Buffer.Edit(edits...)
	l.st.Select(caret, caret)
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
		l.st.Buffer.Edit(editor.Edit{Start: start, End: end, Text: text})
		if !row.header {
			caret += len(text) - (end - start)
		}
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
