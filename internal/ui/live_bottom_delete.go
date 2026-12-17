package ui

import (
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type liveBlockSelectionKind uint8

const (
	liveSelectNone liveBlockSelectionKind = iota
	liveSelectMarkdownTable
	liveSelectBlock
	liveSelectCode
)

type liveBlockSelection struct {
	kind       liveBlockSelectionKind
	version    uint64
	blockStart int
	firstLine  int
	lastLine   int
	row        int
	caret      int
}

// bottomDeleteInput turns a delete below an image, table, code, math, or Mermaid
// block into a blue selection before the next delete removes the block.
func (l *liveReader) bottomDeleteInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputPointerMove || ev.Kind == editor.InputScroll {
		return false
	}
	deleting := bottomDeleteEvent(l.st, ev)
	entering := ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0
	if !deleting && !entering {
		l.clearBlockSelection()
		return false
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	if l.st.ReadOnly || !l.ready || snap.Version() != l.version || ev.Mods != 0 ||
		len(l.st.Selections()) != 1 || sel.Anchor != sel.Head {
		l.clearBlockSelection()
		return false
	}
	if selected, ok := l.activeBlockSelection(snap); ok {
		l.clearBlockSelection()
		if deleting {
			switch selected.kind {
			case liveSelectMarkdownTable:
				l.deleteWholeTable(snap, selected.row)
			case liveSelectBlock, liveSelectCode:
				l.deleteBlockLines(snap, selected.firstLine, selected.lastLine)
			}
		}
		// 选中块时光标已经锚定在它下方的空行
		return true
	}
	if !deleting {
		l.clearBlockSelection()
		return false
	}
	line := snap.LineOf(sel.Head)
	if sel.Head != snap.LineStart(line) || strings.TrimSpace(snap.Line(line)) != "" {
		l.clearBlockSelection()
		return false
	}
	if row, ok := l.tableEndRowAt(line - 1); ok {
		header := l.grid[row-l.grid[row].index]
		l.setBlockSelection(liveBlockSelection{
			kind:       liveSelectMarkdownTable,
			version:    snap.Version(),
			blockStart: header.start,
			row:        row,
			caret:      sel.Head,
		})
		return true
	}
	if code, ok := l.codeAtLine(line - 1); ok && code.lines.last+1 == line {
		l.setBlockSelection(liveBlockSelection{
			kind:      liveSelectCode,
			version:   snap.Version(),
			firstLine: code.lines.first,
			lastLine:  code.lines.last,
			caret:     sel.Head,
		})
		return true
	}
	for _, block := range l.projection.blocks {
		if snap.LineOf(block.end)+1 == line && block.supportsBottomSelect() {
			l.setBlockSelection(liveBlockSelection{
				kind:       liveSelectBlock,
				version:    snap.Version(),
				blockStart: block.start,
				firstLine:  snap.LineOf(block.start),
				lastLine:   snap.LineOf(block.end),
				caret:      sel.Head,
			})
			return true
		}
	}
	if end, ok := l.bottomImageEnd(snap, line); ok {
		l.clearBlockSelection()
		scroll := l.st.ScrollY()
		l.st.Select(end, end)
		l.st.SetScrollY(scroll)
		if l.focusEditor != nil {
			l.focusEditor()
		}
		return true
	}
	l.clearBlockSelection()
	return false
}

func (b liveBlock) isMermaidBlock() bool {
	if b.kind != parser.CodeBlock {
		return false
	}
	_, ok := extractMermaidBlockSource(b.text)
	return ok
}

func (b liveBlock) supportsBottomSelect() bool {
	return b.isHTMLTable() || b.kind == parser.MathBlock || b.isMermaidBlock()
}

func (l *liveReader) deleteBlockLines(snap editor.Snapshot, firstLine, lastLine int) {
	if firstLine < 0 || lastLine < firstLine || lastLine >= snap.LineCount() {
		return
	}
	nextLine := lastLine + 1
	if nextLine < snap.LineCount()-1 && snap.Line(nextLine) == "" && (firstLine == 0 || snap.Line(firstLine-1) == "") {
		nextLine++
	}
	start := snap.LineStart(firstLine)
	end := snap.Len()
	if nextLine < snap.LineCount() {
		end = snap.LineStart(nextLine)
		if nextLine == snap.LineCount()-1 && snap.Line(nextLine) == "" && firstLine > 0 && snap.Line(firstLine-1) == "" {
			start = snap.LineStart(firstLine - 1)
		}
	} else if firstLine > 0 && snap.Line(firstLine-1) == "" {
		start = snap.LineStart(firstLine - 1)
	}
	caret := 0
	for line := firstLine - 1; line >= 0; line-- {
		if strings.Trim(snap.Line(line), " \t") != "" {
			caret = snap.LineEnd(line)
			break
		}
	}
	l.st.Buffer.Edit(editor.Edit{Start: start, End: end})
	l.st.Select(caret, caret)
	l.st.Refresh()
}

func bottomDeleteEvent(st *editor.State, ev editor.InputEvent) bool {
	switch ev.Kind {
	case editor.InputKeyDown:
		return ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete)
	case editor.InputCommand:
		cmd := st.InputCommand(ev)
		return cmd == editor.Backspace || cmd == editor.Delete
	default:
		return false
	}
}

func (l *liveReader) activeBlockSelection(snap editor.Snapshot) (liveBlockSelection, bool) {
	selected := l.blockSelection
	if selected.kind == liveSelectNone || selected.version != snap.Version() {
		return liveBlockSelection{}, false
	}
	sel := l.st.Selection()
	if len(l.st.Selections()) != 1 || sel.Anchor != selected.caret || sel.Head != selected.caret {
		return liveBlockSelection{}, false
	}
	switch selected.kind {
	case liveSelectMarkdownTable:
		if selected.row < 0 || selected.row >= len(l.grid) {
			return liveBlockSelection{}, false
		}
		header := l.grid[selected.row-l.grid[selected.row].index]
		if header.start != selected.blockStart {
			return liveBlockSelection{}, false
		}
	case liveSelectCode:
		code, ok := l.codeAtLine(selected.firstLine)
		if !ok || code.lines.first != selected.firstLine || code.lines.last != selected.lastLine {
			return liveBlockSelection{}, false
		}
	case liveSelectBlock:
		if selected.firstLine < 0 || selected.lastLine >= snap.LineCount() {
			return liveBlockSelection{}, false
		}
	}
	return selected, true
}

func (l *liveReader) clearBlockSelection() {
	l.setBlockSelection(liveBlockSelection{})
}

func (l *liveReader) setBlockSelection(next liveBlockSelection) {
	if l.blockSelection == next {
		return
	}
	l.blockSelection = next
	if l.blockSelectionGen != nil {
		l.blockSelectionGen.Update(func(gen uint64) uint64 { return gen + 1 })
	}
	l.st.Refresh()
}

func (l *liveReader) selectedImageEnd(snap editor.Snapshot) (int, bool) {
	if !l.ready || l.st.ReadOnly || snap.Version() != l.version || len(l.st.Selections()) != 1 {
		return 0, false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return 0, false
	}
	block, ok := l.imageBlockAt(snap, sel.Head)
	if !ok || !block.imageOnly {
		return 0, false
	}
	for _, item := range block.images.Items {
		if item.End > item.Start && item.End == sel.Head {
			return item.End, true
		}
	}
	return 0, false
}

func (l *liveReader) bottomImageEnd(snap editor.Snapshot, line int) (int, bool) {
	if line <= 0 {
		return 0, false
	}
	for _, block := range l.projection.blocks {
		if len(block.images.Items) == 0 || !block.imageOnly || l.isEditingImageLine(snap.LineOf(block.start)) {
			continue
		}
		if snap.LineOf(block.end)+1 != line {
			continue
		}
		for i := len(block.images.Items) - 1; i >= 0; i-- {
			if item := block.images.Items[i]; item.End > item.Start {
				return item.End, true
			}
		}
	}
	return 0, false
}
