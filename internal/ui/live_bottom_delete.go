package ui

import (
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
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

type liveBlockDeleteLanding struct {
	line, at      int
	firstGap      int
	gaps          []float32
	above         float32
	prefix        string
	removedLine   int
	removedSource string
}

// rememberBlockDeleteLanding keeps the spacing that was visible above the
// block, even when removing it changes how Markdown classifies the blank lines.
func (l *liveReader) rememberBlockDeleteLanding(snap editor.Snapshot, caret, removedLine int, top float32) {
	line := snap.LineOf(caret)
	first := line
	for first > 0 && strings.TrimSpace(snap.Line(first-1)) == "" {
		first--
	}
	landing := liveBlockDeleteLanding{
		line: line, at: caret, firstGap: first,
		above:         max(0, top-l.lineY(line)),
		prefix:        snap.Slice(snap.LineStart(max(0, first-1)), caret),
		removedLine:   removedLine,
		removedSource: snap.Line(removedLine),
	}
	for _, style := range l.st.LineStyles() {
		if style.Line >= line {
			break
		}
		if style.Line >= first && style.Navigation.Skip && style.LineHeight > 0 && style.LineHeight < l.st.LineHeight {
			if landing.gaps == nil {
				landing.gaps = make([]float32, line-first)
			}
			landing.gaps[style.Line-first] = style.LineHeight
		}
	}
	l.blockDeleteLanding = landing
}

func (g *liveBlockDeleteLanding) reconcile(snap editor.Snapshot) {
	if g.above == 0 && len(g.gaps) == 0 {
		return
	}
	if g.line >= snap.LineCount() || snap.LineStart(g.line) != g.at ||
		snap.Slice(snap.LineStart(max(0, g.firstGap-1)), g.at) != g.prefix ||
		snap.Line(g.removedLine) == g.removedSource {
		*g = liveBlockDeleteLanding{}
	}
}

func (g liveBlockDeleteLanding) gapAt(line int) float32 {
	i := line - g.firstGap
	if i >= 0 && i < len(g.gaps) {
		return g.gaps[i]
	}
	return 0
}

func (g liveBlockDeleteLanding) addSpace(blocks []editor.Block) []editor.Block {
	if g.above <= 0 {
		return blocks
	}
	return append(blocks, editor.Block{
		Line: g.line, Above: true, Height: g.above,
		Content: func(el ui.Element, _ editor.Block) { el.Style(s.Height(g.above)) },
	})
}

// backspaceFromBlockLanding removes the collapsed separators as one visible line break.
func (l *liveReader) backspaceFromBlockLanding(snap editor.Snapshot, at int, ev editor.InputEvent) bool {
	g := &l.blockDeleteLanding
	if len(g.gaps) == 0 || at != g.at || g.line == 0 || snap.Line(g.line) != "" ||
		l.st.InputCommand(ev) != editor.Backspace {
		return false
	}

	first := g.line
	for g.gapAt(first-1) > 0 {
		first--
	}
	target := max(0, first-1)
	start := 0
	if first > 0 {
		start = snap.LineEnd(target)
		rowStart := snap.LineStart(target)
		_, image := l.imageBlockAt(snap, rowStart)
		_, code := l.codeAtLine(target)
		if image || code || l.tableEndsAt(target) || l.opaqueBlockAt(snap, rowStart) {
			// 保留前一个块的分隔，后续删除仍走块下方的两段式交互
			if first == g.line {
				return false
			}
			target = g.line - 1
			start = snap.LineEnd(target)
		}
	}
	end := at
	if first > 0 && start < at-1 && strings.TrimSpace(snap.Line(g.line+1)) != "" {
		// 留一条空行隔开后文，尤其是紧邻的图片或表格
		end--
	}

	remaining := max(0, target-g.firstGap)
	if remaining == 0 {
		*g = liveBlockDeleteLanding{}
	} else {
		g.gaps = g.gaps[:remaining]
		g.line, g.at = target, snap.LineStart(target)
		g.above = 0
		g.prefix = snap.Slice(snap.LineStart(max(0, g.firstGap-1)), g.at)
	}
	l.st.Select(start, end)
	return l.st.Run(editor.Backspace)
}

// bottomDeleteInput turns a delete below an image, table, code, math, or Mermaid
// block into a blue selection before the next delete removes the block.
func (l *liveReader) bottomDeleteInput(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputPointerMove || ev.Kind == editor.InputScroll {
		return false
	}
	deleting := bottomDeleteEvent(l.st, ev)
	entering := ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0
	copying := l.st.InputCommand(ev) == editor.Copy
	if !deleting && !entering && !copying {
		l.clearBlockSelection()
		return false
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	if copying {
		if l.ready && snap.Version() == l.version {
			if selected, ok := l.activeBlockSelection(snap); ok {
				var text string
				switch selected.kind {
				case liveSelectMarkdownTable:
					text = l.markdownTableSource(snap, selected.row)
				case liveSelectBlock, liveSelectCode:
					text = snap.Slice(snap.LineStart(selected.firstLine), snap.LineEnd(selected.lastLine))
				}
				if text != "" {
					ui.Current().Clipboard().SetText(text)
					return true
				}
			}
		}
		l.clearBlockSelection()
		return false
	}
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
				l.deleteBlockLines(snap, selected.firstLine, selected.lastLine+1, nil)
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
	return l.backspaceFromBlockLanding(snap, sel.Head, ev)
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

func (l *liveReader) deleteBlockLines(snap editor.Snapshot, firstLine, nextLine int, animate func(int, int)) {
	blankBefore := firstLine > 0 && snap.Line(firstLine-1) == ""
	blankAfter := nextLine < snap.LineCount() && snap.Line(nextLine) == ""
	followingLine := nextLine
	if blankAfter {
		followingLine++
	}
	followingBlock := followingLine < snap.LineCount() && (l.tableRowAt(followingLine) >= 0 ||
		l.inCode(snap.LineStart(followingLine)) || l.imageStartsAt(snap, followingLine) || l.opaqueBlockAt(snap, snap.LineStart(followingLine)))
	removeTrailingBlank := blankAfter && nextLine < snap.LineCount()-1 && (blankBefore || firstLine == 0 && !followingBlock)
	if removeTrailingBlank {
		nextLine++
	}
	start := snap.LineStart(firstLine)
	caret := start
	var replacement string
	if blankBefore && (removeTrailingBlank || followingBlock && !blankAfter) {
		// 复用保留下来的分隔行，光标仍在原块位置的左侧
		caret = snap.LineStart(firstLine - 1)
	} else if followingBlock && !blankAfter {
		replacement = "\n"
	}
	top := l.lineY(firstLine)
	if row := l.tableRowAt(firstLine); row >= 0 && l.grid[row].header {
		top = l.tableRowY(l.grid[row])
	} else if code, ok := l.codeAtLine(firstLine); ok {
		top = l.lineY(code.body.first)
	}
	l.rememberBlockDeleteLanding(snap, caret, firstLine, top)
	if animate != nil {
		animate(nextLine, snap.LineOf(caret))
	}
	l.st.ReplaceRange(start, snap.LineStart(nextLine), replacement, caret)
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
