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
	caret       int
}

// bottomDeleteInput turns a delete below an image or table into a selection
// before the next delete removes the block.
func (l *liveReader) bottomDeleteInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputPointerMove || ev.Kind == editor.InputScroll {
		return false
	}
	if !bottomDeleteEvent(l.st, ev) {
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
		l.tableSelection = liveTableSelection{}
		l.deleteWholeTable(snap, selected.row)
		return true
	}
	line := snap.LineOf(sel.Head)
	if sel.Head != snap.LineStart(line) || strings.TrimSpace(snap.Line(line)) != "" {
		l.clearTableSelection()
		return false
	}
	if row, ok := l.tableEndRowAt(line - 1); ok {
		header := l.grid[row-l.grid[row].index]
		l.tableSelection = liveTableSelection{
			active:      true,
			version:     snap.Version(),
			headerStart: header.start,
			row:         row,
			caret:       sel.Head,
		}
		l.st.Refresh()
		return true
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
	if selected.row < 0 || selected.row >= len(l.grid) {
		return liveTableSelection{}, false
	}
	header := l.grid[selected.row-l.grid[selected.row].index]
	if header.start != selected.headerStart {
		return liveTableSelection{}, false
	}
	return selected, true
}

func (l *liveReader) clearTableSelection() {
	if !l.tableSelection.active {
		return
	}
	l.tableSelection = liveTableSelection{}
	l.st.Refresh()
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
