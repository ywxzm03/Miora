package ui

import (
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui"
)

type liveTableSelection struct {
	active      bool
	version     uint64
	headerStart int
	row         int
	htmlEnd     int
	caret       int
}

// bottomDeleteInput turns a delete below an image or table into a selection
// before the next delete removes the block.
func (l *liveReader) bottomDeleteInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputPointerMove || ev.Kind == editor.InputScroll {
		return false
	}
	deleting := bottomDeleteEvent(l.st, ev)
	entering := ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0
	if !deleting && !entering {
		l.clearTableSelection()
		return false
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	if l.st.ReadOnly || !l.ready || snap.Version() != l.version || ev.Mods != 0 ||
		len(l.st.Selections()) != 1 || sel.Anchor != sel.Head {
		l.clearTableSelection()
		return false
	}
	if selected, ok := l.activeTableSelection(snap); ok {
		l.setTableSelection(liveTableSelection{})
		if deleting {
			if selected.row >= 0 {
				l.deleteWholeTable(snap, selected.row)
			} else {
				l.deleteTableLines(snap, snap.LineOf(selected.headerStart), snap.LineOf(selected.htmlEnd)+1, nil)
			}
		}
		// 选中表格时光标已经锚定在它下方的空行
		return true
	}
	if !deleting {
		l.clearTableSelection()
		return false
	}
	line := snap.LineOf(sel.Head)
	if sel.Head != snap.LineStart(line) || strings.TrimSpace(snap.Line(line)) != "" {
		l.clearTableSelection()
		return false
	}
	if row, ok := l.tableEndRowAt(line - 1); ok {
		header := l.grid[row-l.grid[row].index]
		l.setTableSelection(liveTableSelection{
			active:      true,
			version:     snap.Version(),
			headerStart: header.start,
			row:         row,
			caret:       sel.Head,
		})
		return true
	}
	for _, block := range l.projection.blocks {
		if snap.LineOf(block.end)+1 == line && block.isHTMLTable() {
			l.setTableSelection(liveTableSelection{
				active: true, version: snap.Version(), headerStart: block.start, htmlEnd: block.end, row: -1, caret: sel.Head,
			})
			return true
		}
	}
	if end, ok := l.bottomImageEnd(snap, line); ok {
		l.clearTableSelection()
		scroll := l.st.ScrollY()
		l.st.Select(end, end)
		l.st.SetScrollY(scroll)
		if l.focusEditor != nil {
			l.focusEditor()
		}
		return true
	}
	l.clearTableSelection()
	return false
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

func (l *liveReader) activeTableSelection(snap editor.Snapshot) (liveTableSelection, bool) {
	selected := l.tableSelection
	if !selected.active || selected.version != snap.Version() {
		return liveTableSelection{}, false
	}
	sel := l.st.Selection()
	if len(l.st.Selections()) != 1 || sel.Anchor != selected.caret || sel.Head != selected.caret {
		return liveTableSelection{}, false
	}
	if selected.row < 0 {
		return selected, true
	}
	if selected.row >= len(l.grid) {
		return liveTableSelection{}, false
	}
	header := l.grid[selected.row-l.grid[selected.row].index]
	if header.start != selected.headerStart {
		return liveTableSelection{}, false
	}
	return selected, true
}

func (l *liveReader) clearTableSelection() {
	l.setTableSelection(liveTableSelection{})
}

func (l *liveReader) setTableSelection(next liveTableSelection) {
	if l.tableSelection == next {
		return
	}
	l.tableSelection = next
	if l.tableSelectionGen != nil {
		l.tableSelectionGen.Update(func(gen uint64) uint64 { return gen + 1 })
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
