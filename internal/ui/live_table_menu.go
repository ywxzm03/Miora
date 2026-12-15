package ui

import (
	"sort"
	"time"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"mdx/internal/l10n"
)

type liveTableMenuTarget struct {
	version     uint64
	row, column int
}

func (l *liveReader) mountReaderMenus(wrap, editorEl ui.Element, active func() bool, edited func()) {
	open := ui.NewSignal(false)
	anchor := ui.NewSignal(ui.Point{})
	insertOpen := ui.NewSignal(false)
	insertAnchor := ui.NewSignal(ui.Point{})
	var target liveTableMenuTarget
	var insertTarget liveInsertMenuTarget
	previous := l.st.OnContextMenu
	l.st.OnContextMenu = func(at ui.Point) bool {
		if active() && !l.st.ReadOnly {
			l.finishTableMotion()
			x, y, ok := editorEl.WindowToLocal(at.X, at.Y)
			if ok {
				if cell, hit := l.tableMenuTargetAt(ui.Point{X: x, Y: y}); hit {
					left, top, _ := wrap.WindowToLocal(at.X, at.Y)
					target = cell
					anchor.Set(ui.Point{X: left, Y: top})
					editorEl.Focus()
					open.Set(true)
					return true
				}
				if cell, hit := l.insertMenuTargetAt(ui.Point{X: x, Y: y}); hit {
					left, top, _ := wrap.WindowToLocal(at.X, at.Y)
					insertTarget = cell
					insertAnchor.Set(ui.Point{X: left, Y: top})
					l.st.Select(cell.offset, cell.offset)
					editorEl.Focus()
					insertOpen.Set(true)
					return true
				}
			}
		}
		return previous != nil && previous(at)
	}
	ui.OnCleanup(func() { l.st.OnContextMenu = previous })
	ui.Watch(l.st.Version, func(_, _ uint64) {
		open.Set(false)
		insertOpen.Set(false)
	})
	ui.Themed(popoverMenuTheme()).Style(
		s.Position(s.Absolute), s.Width(1), s.Height(1), s.Opacity(0),
		s.Left(func() float32 { return anchor.Get().X }),
		s.Top(func() float32 { return anchor.Get().Y }),
	).Children(func() {
		ui.Box().Style(s.Width(1), s.Height(1)).TabStop(false).AccessHidden(true).
			PopoverMenuButton(func(m *ui.Menu) {
				cell := target
				if !active() || l.st.Buffer.Version() != cell.version || l.version != cell.version {
					return
				}
				l.buildTableMenu(m, cell, func() {
					editorEl.Focus()
					edited()
				})
			}, ui.PopoverMenuButtonOptions{Open: open})
	})
	ui.Themed(popoverMenuTheme()).Style(
		s.Position(s.Absolute), s.Width(1), s.Height(1), s.Opacity(0),
		s.Left(func() float32 { return insertAnchor.Get().X }),
		s.Top(func() float32 { return insertAnchor.Get().Y }),
	).Children(func() {
		ui.Box().Style(s.Width(1), s.Height(1)).TabStop(false).AccessHidden(true).
			PopoverMenuButton(func(m *ui.Menu) {
				target := insertTarget
				if !active() || l.st.Buffer.Version() != target.version || l.version != target.version {
					return
				}
				l.buildInsertMenu(m, target, func() {
					editorEl.Focus()
					edited()
				})
			}, ui.PopoverMenuButtonOptions{Open: insertOpen})
	})
}

func (l *liveReader) tableMenuTargetAt(point ui.Point) (liveTableMenuTarget, bool) {
	version := l.st.Buffer.Version()
	if !l.ready || version != l.version {
		return liveTableMenuTarget{}, false
	}
	first, last := l.st.VisibleLines()
	start := sort.Search(len(l.grid), func(index int) bool { return l.grid[index].line >= first })
	for index := start; index < len(l.grid) && l.grid[index].line <= last; index++ {
		row := l.grid[index]
		caret, ok := l.st.Rect(row.lineStart)
		top := caret.Y - (row.height-caret.H)/2
		if !ok || point.Y < top || point.Y >= top+row.height || point.X < caret.X {
			continue
		}
		x := caret.X
		for column, cell := range row.cells {
			x += cell.width
			if point.X < x {
				return liveTableMenuTarget{version: version, row: index, column: column}, true
			}
		}
	}
	return liveTableMenuTarget{}, false
}

func (l *liveReader) buildTableMenu(m *ui.Menu, target liveTableMenuTarget, edited func()) {
	stylePopoverMenu(m)
	m.Style(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.12}}}),
		s.Enter(s.Translate(0, -3), s.Opacity(0)),
	)
	row, column := l.grid[target.row], target.column
	apply := func(edit func(editor.Snapshot)) func() {
		return func() {
			snap := l.st.Buffer.Snapshot()
			if l.st.ReadOnly || snap.Version() != target.version {
				return
			}
			edit(snap)
			edited()
		}
	}
	m.Item(l10n.T("向上增加一行")).OnClick(apply(func(snap editor.Snapshot) { l.insertTableRow(snap, row, column, true) }))
	m.Item(l10n.T("向下增加一行")).OnClick(apply(func(snap editor.Snapshot) { l.insertTableRow(snap, row, column, false) }))
	m.Item(l10n.T("向左增加一列")).OnClick(apply(func(snap editor.Snapshot) { l.editTableColumn(snap, target.row, column, true) }))
	m.Item(l10n.T("向右增加一列")).OnClick(apply(func(snap editor.Snapshot) { l.editTableColumn(snap, target.row, column+1, true) }))
	m.Separator()
	m.Submenu(l10n.T("列对齐方式"), func(sub *ui.Menu) {
		align := row.cells[column].align
		if align == parser.AlignNone {
			align = parser.AlignLeft
		}
		for _, option := range []struct {
			label string
			align parser.Align
		}{{"左对齐", parser.AlignLeft}, {"居中对齐", parser.AlignCenter}, {"右对齐", parser.AlignRight}} {
			sub.Item(l10n.T(option.label)).Radio(align == option.align).OnClick(apply(func(snap editor.Snapshot) {
				l.alignTableColumn(snap, target.row, column, option.align)
			}))
		}
	})
	m.Separator()
	m.Item(l10n.T("删除当前行")).Danger().Disabled(row.header && row.rowCount == 1).OnClick(apply(func(snap editor.Snapshot) { l.deleteTableRow(snap, target.row, column) }))
	m.Item(l10n.T("删除当前列")).Danger().Disabled(row.columns == 1).OnClick(apply(func(snap editor.Snapshot) {
		l.editTableColumn(snap, target.row, column, false)
	}))
	m.Item(l10n.T("删除表格")).Danger().OnClick(apply(func(snap editor.Snapshot) { l.deleteWholeTable(snap, target.row) }))
}
