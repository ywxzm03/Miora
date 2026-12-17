package ui

import (
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const liveBlockInsertSeparator = "\n\n"

type liveBlockInsert struct {
	active     bool
	top        bool
	at         int
	caret      int
	entry      int
	blockStart int
	blockText  string
	version    uint64
}

type liveBlockSeparator struct {
	top        bool
	blockStart int
	blockText  string
	remove     int
}

func (separator liveBlockSeparator) compactImageGap() bool {
	return !separator.top && separator.remove == 1
}

func (l *liveReader) compactImageGapLines(snap editor.Snapshot) map[int]bool {
	var lines map[int]bool
	for _, separator := range l.blockSeparators {
		if separator.compactImageGap() {
			if lines == nil {
				lines = make(map[int]bool)
			}
			blockEnd := separator.blockStart + len(separator.blockText)
			lines[snap.LineOf(blockEnd)+1] = true
		}
	}
	return lines
}

// enterBlockInsert makes room for a paragraph before or after a leading/trailing block.
func (l *liveReader) enterBlockInsert(snap editor.Snapshot, top bool, at, entry int, block liveRange) bool {
	if l.st.ReadOnly || !l.ready || snap.Version() != l.version {
		return false
	}
	blockText := snap.Slice(block.start, block.end)
	l.st.Buffer.Edit(editor.Edit{Start: at, End: at, Text: liveBlockInsertSeparator})
	caret := at
	if top {
		block.start += len(liveBlockInsertSeparator)
	} else {
		caret += len(liveBlockInsertSeparator)
	}
	l.setBlockInsert(liveBlockInsert{
		active:     true,
		top:        top,
		at:         at,
		caret:      caret,
		entry:      entry,
		blockStart: block.start,
		blockText:  blockText,
		version:    l.st.Buffer.Version(),
	})
	scroll := l.st.ScrollY()
	l.st.Select(caret, caret)
	if top {
		l.st.SetScrollY(scroll)
	}
	if l.focusEditor != nil {
		l.focusEditor()
	}
	l.st.Refresh()
	return true
}

func (l *liveReader) setBlockInsert(state liveBlockInsert) {
	l.blockInsert = state
	if l.blockInsertGen != nil {
		l.blockInsertGen.Set(l.blockInsertGen.Peek() + 1)
	}
}

func (l *liveReader) clearBlockInsert() {
	if l.blockInsert.active {
		l.setBlockInsert(liveBlockInsert{})
	}
}

func (l *liveReader) blockInsertInput(ev editor.InputEvent) bool {
	if !l.blockInsert.active {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	sel := l.st.Selection()
	if snap.Version() != l.blockInsert.version || sel.Anchor != l.blockInsert.caret ||
		sel.Head != l.blockInsert.caret || len(l.st.Selections()) != 1 {
		l.clearBlockInsert()
		return false
	}
	switch ev.Kind {
	case editor.InputText:
		l.trackBlockInsertText(snap)
		// 让原生输入直接落在预留段落里，输入法组合也走同一条路径
		l.clearBlockInsert()
		return false
	case editor.InputCommand:
		switch ev.Text {
		case "cut", "delete":
			return l.cancelBlockInsert()
		case "copy":
			return true
		case "paste", "pasteAndMatchStyle":
			if ui.Current().Clipboard().Text() != "" {
				l.trackBlockInsertText(snap)
			}
			l.clearBlockInsert()
			return false
		default:
			l.clearBlockInsert()
			return false
		}
	case editor.InputKeyDown:
		if ev.Mods != 0 {
			if l.st.InputCommand(ev) == editor.Paste {
				if ui.Current().Clipboard().Text() != "" {
					l.trackBlockInsertText(snap)
				}
				l.clearBlockInsert()
				return false
			}
			l.clearBlockInsert()
			return false
		}
		switch ev.Key {
		case ui.KeyLeft:
			if l.blockInsert.top {
				return true
			}
			return l.cancelBlockInsert()
		case ui.KeyRight:
			if l.blockInsert.top {
				return l.cancelBlockInsert()
			}
			return true
		case ui.KeyUp:
			if l.blockInsert.top {
				return true
			}
			return l.cancelBlockInsert()
		case ui.KeyDown:
			if l.blockInsert.top {
				return l.cancelBlockInsert()
			}
			return true
		case ui.KeyEscape, ui.KeyBackspace, ui.KeyDelete:
			return l.cancelBlockInsert()
		case ui.KeyEnter:
			state := l.blockInsert
			l.clearBlockInsert()
			if state.top {
				// 替换临时换行，让撤销直接回到插入前
				l.st.Buffer.Undo()
				version := l.st.Buffer.Version()
				l.st.Buffer.Edit(editor.Edit{Start: state.at, End: state.at, Text: "\n"})
				l.preserveBlank = true
				l.preserveBlankFrom = 0
				l.preserveBlankVersion = version
				l.st.Select(state.caret, state.caret)
				if l.focusEditor != nil {
					l.focusEditor()
				}
				return true
			}
			return false
		default:
			l.clearBlockInsert()
			return false
		}
	case editor.InputPointerDown:
		l.cancelBlockInsert()
		return false
	default:
		l.clearBlockInsert()
		return false
	}
}

// settleBlockInsert tracks the separator when input bypasses OnInput, as IME composition does.
func (l *liveReader) settleBlockInsert(snap editor.Snapshot, head int) {
	if !l.blockInsert.active {
		return
	}
	state := l.blockInsert
	if snap.Version() != state.version && head != state.caret {
		l.trackBlockInsertChange(snap, head)
		l.setBlockInsert(liveBlockInsert{})
		return
	}
	if snap.Version() != state.version || head != state.caret {
		l.setBlockInsert(liveBlockInsert{})
	}
}

func (l *liveReader) trackBlockInsertChange(snap editor.Snapshot, head int) {
	state := l.blockInsert
	if state.blockText == "" {
		return
	}
	if state.top {
		at := head + len(liveBlockInsertSeparator)
		if at > snap.Len() || snap.Slice(head, at) != liveBlockInsertSeparator ||
			!strings.HasPrefix(snap.Slice(at, snap.Len()), state.blockText) {
			return
		}
		l.rememberBlockSeparator(liveBlockSeparator{
			top:        true,
			blockStart: at,
			blockText:  state.blockText,
			remove:     len(liveBlockInsertSeparator),
		}, snap.String())
		return
	}
	blockEnd := state.blockStart + len(state.blockText)
	if blockEnd+len(liveBlockInsertSeparator) > snap.Len() ||
		snap.Slice(state.blockStart, blockEnd) != state.blockText ||
		snap.Slice(blockEnd, blockEnd+len(liveBlockInsertSeparator)) != liveBlockInsertSeparator {
		return
	}
	l.rememberBlockSeparator(liveBlockSeparator{
		top:        false,
		blockStart: state.blockStart,
		blockText:  state.blockText,
		remove:     len(liveBlockInsertSeparator),
	}, snap.String())
}

func (l *liveReader) cancelBlockInsert() bool {
	state := l.blockInsert
	l.clearBlockInsert()
	snap := l.st.Buffer.Snapshot()
	if snap.Version() == state.version {
		l.st.Buffer.Edit(editor.Edit{Start: state.at, End: state.at + len(liveBlockInsertSeparator)})
	}
	entry := min(state.entry, l.st.Buffer.Len())
	scroll := l.st.ScrollY()
	l.st.Select(entry, entry)
	l.st.SetScrollY(scroll)
	if l.focusEditor != nil {
		l.focusEditor()
	}
	l.st.Refresh()
	return true
}

func liveBlockAtTop(snap editor.Snapshot, start int) bool {
	return snap.LineOf(start) == 0 && strings.TrimSpace(snap.Slice(0, start)) == ""
}

func liveBlockAtBottom(snap editor.Snapshot, start, end int) bool {
	startLine, endLine := snap.LineOf(start), snap.LineOf(end)
	if strings.TrimSpace(snap.Slice(snap.LineStart(startLine), start)) != "" {
		return false
	}
	// 单个文末换行仍是文档底部；额外的空行说明块下方已有可编辑行
	if endLine+1 >= snap.LineCount() {
		return true
	}
	return endLine+2 == snap.LineCount() && strings.TrimSpace(snap.Line(endLine+1)) == ""
}

func liveBlockInsertLines(snap editor.Snapshot, state liveBlockInsert) (int, int) {
	if !state.active || snap.Version() != state.version {
		return -1, -1
	}
	first := snap.LineOf(state.at)
	if !state.top {
		first++
	}
	return first, first + 1
}

// keepBlocksAroundBlankLine preserves Markdown separation when an existing blank becomes prose.
func (l *liveReader) keepBlocksAroundBlankLine(start, end int) (int, int) {
	if l.st.ReadOnly || start != end || len(l.st.Selections()) != 1 {
		return start, end
	}
	snap := l.st.Buffer.Snapshot()
	if !l.ready || snap.Version() != l.version {
		return start, end
	}
	if imageEnd, selected := l.selectedImageEnd(snap); selected && start == imageEnd {
		block, _ := l.imageBlockAt(snap, imageEnd)
		next := snap.LineOf(block.end) + 1
		at := snap.LineStart(next)
		if next >= snap.LineCount() || strings.TrimSpace(snap.Line(next)) != "" {
			separator := "\n"
			if block.kind == parser.HTMLBlock {
				separator = "\n\n"
			}
			l.st.Buffer.Edit(editor.Edit{Start: at, End: at, Text: separator})
			if next >= snap.LineCount() {
				at += len(separator)
			} else {
				at += len(separator) - 1
			}
			l.st.Select(at, at)
			return at, at
		}
		start, end = at, at
		l.st.Select(at, at)
	}
	line := snap.LineOf(start)
	if strings.TrimSpace(snap.Line(line)) != "" {
		return start, end
	}
	var edits []editor.Edit
	var aboveImage liveBlockSeparator
	shift := 0
	if line > 0 {
		imageEnd := snap.LineEnd(line - 1)
		if block, ok := l.imageBlockAt(snap, imageEnd); ok && block.kind == parser.HTMLBlock && snap.LineOf(block.end) == line-1 {
			// HTML 图片块需要空行，否则后面的正文会被当成 HTML
			at := snap.LineStart(line)
			edits = append(edits, editor.Edit{Start: at, End: at, Text: "\n"})
			shift = 1
			imageStart := snap.LineStart(snap.LineOf(block.start))
			aboveImage = liveBlockSeparator{blockStart: imageStart, blockText: snap.Slice(imageStart, imageEnd), remove: shift}
		}
	}
	blockStart := -1
	if line+1 < snap.LineCount() {
		row := l.tableRowAt(line + 1)
		code, isCode := l.codeAtLine(line + 1)
		beforeIndentedCode := isCode && code.lines.first == line+1 && code.lines.first == code.body.first
		if (row >= 0 && l.grid[row].header) || l.imageStartsAt(snap, line+1) || beforeIndentedCode {
			at := snap.LineStart(line + 1)
			edits = append(edits, editor.Edit{Start: at, End: at, Text: "\n"})
			blockStart = at + shift + 1
		}
	}
	if len(edits) == 0 {
		return start, end
	}
	l.st.Buffer.Edit(edits...)
	current := l.st.Buffer.Snapshot()
	if shift != 0 {
		l.rememberBlockSeparator(aboveImage, current.String())
	}
	if blockText, ok := liveBlockTextAt(current, blockStart); ok {
		l.rememberBlockSeparator(liveBlockSeparator{
			top:        true,
			blockStart: blockStart,
			blockText:  blockText,
			remove:     1,
		}, current.String())
	}
	l.st.Refresh()
	return start + shift, end + shift
}

func liveBlockTextAt(snap editor.Snapshot, start int) (string, bool) {
	if start < 0 || start >= snap.Len() || (start > 0 && snap.Slice(start-1, start) != "\n") {
		return "", false
	}
	first := snap.LineOf(start)
	last := first
	for last+1 < snap.LineCount() && strings.TrimSpace(snap.Line(last+1)) != "" {
		last++
	}
	end := snap.LineEnd(last)
	if end <= start {
		return "", false
	}
	return snap.Slice(start, end), true
}

func (l *liveReader) trackBlockInsertText(snap editor.Snapshot) {
	state := l.blockInsert
	l.rememberBlockSeparator(liveBlockSeparator{
		top:        state.top,
		blockStart: state.blockStart,
		blockText:  state.blockText,
		remove:     len(liveBlockInsertSeparator),
	}, snap.String())
}

func (l *liveReader) rememberBlockSeparator(separator liveBlockSeparator, source string) {
	separators := l.blockSeparators[:0]
	for _, existing := range l.blockSeparators {
		if existing.top == separator.top && existing.blockStart == separator.blockStart {
			continue
		}
		separators = append(separators, existing)
	}
	l.blockSeparators = append(separators, separator)
	if len(l.blockSeparators) > 32 {
		l.blockSeparators = append([]liveBlockSeparator(nil), l.blockSeparators[len(l.blockSeparators)-32:]...)
	}
	l.blockSeparatorSource = source
}

func (l *liveReader) reconcileBlockSeparators(source string) {
	if len(l.blockSeparators) == 0 {
		l.blockSeparatorSource = source
		return
	}
	previous := l.blockSeparatorSource
	if previous == source {
		return
	}
	prefix := 0
	for prefix < len(previous) && prefix < len(source) && previous[prefix] == source[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(previous)-prefix && suffix < len(source)-prefix &&
		previous[len(previous)-1-suffix] == source[len(source)-1-suffix] {
		suffix++
	}
	oldEnd := len(previous) - suffix
	delta := len(source) - len(previous)
	separators := l.blockSeparators[:0]
	for _, separator := range l.blockSeparators {
		switch {
		case separator.blockStart < prefix:
		case separator.blockStart >= oldEnd:
			separator.blockStart += delta
		default:
			continue
		}
		if separator.blockStart < 0 || separator.blockStart >= len(source) ||
			(separator.blockStart > 0 && source[separator.blockStart-1] != '\n') ||
			!strings.HasPrefix(source[separator.blockStart:], separator.blockText) {
			continue
		}
		if separator.compactImageGap() && !strings.HasPrefix(source[separator.blockStart+len(separator.blockText):], liveBlockInsertSeparator) {
			continue
		}
		separators = append(separators, separator)
	}
	l.blockSeparators = separators
	l.blockSeparatorSource = source
}

func (l *liveReader) deleteTrackedBlockSeparator(ev editor.InputEvent) bool {
	if l.st.ReadOnly || len(l.blockSeparators) == 0 || len(l.st.Selections()) != 1 {
		return false
	}
	cmd := l.st.InputCommand(ev)
	snap := l.st.Buffer.Snapshot()
	l.reconcileBlockSeparators(snap.String())
	if len(l.blockSeparators) == 0 {
		return false
	}
	var start, end int
	switch cmd {
	case editor.Cut:
		sel := l.st.Selection()
		if sel.Anchor == sel.Head {
			return false
		}
		start, end = min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	case editor.Backspace, editor.Delete, editor.DeleteWordLeft, editor.DeleteWordRight,
		editor.DeleteSubwordLeft, editor.DeleteSubwordRight, editor.DeleteToLineStart, editor.DeleteToLineEnd:
		var ok bool
		start, end, ok = l.st.DeletionRange(ev)
		if !ok {
			return false
		}
	default:
		return false
	}
	line := snap.LineOf(start)
	lineStart, lineEnd := snap.LineStart(line), snap.LineEnd(line)
	if start < lineStart || end > lineEnd || start >= end ||
		strings.TrimSpace(snap.Slice(lineStart, lineEnd)) == "" ||
		strings.TrimSpace(snap.Slice(lineStart, start)+snap.Slice(end, lineEnd)) != "" {
		return false
	}
	var beforeText, afterText editor.Edit
	for _, separator := range l.blockSeparators {
		blockLine := snap.LineOf(separator.blockStart)
		blockEnd := separator.blockStart + len(separator.blockText)
		if snap.LineStart(blockLine) != separator.blockStart || blockEnd > snap.Len() ||
			snap.Slice(separator.blockStart, blockEnd) != separator.blockText {
			continue
		}
		remove := separator.remove
		if remove <= 0 {
			remove = 1
		}
		if separator.top {
			if blockLine != line+2 || strings.TrimSpace(snap.Line(line+1)) != "" {
				continue
			}
			separatorStart := separator.blockStart - remove
			if separatorStart < end || separatorStart < 0 || separatorStart >= snap.Len() ||
				snap.Slice(separatorStart, separator.blockStart) != strings.Repeat("\n", remove) {
				continue
			}
			afterText = editor.Edit{Start: separatorStart, End: separator.blockStart}
		} else {
			lastBlockLine := snap.LineOf(blockEnd - 1)
			if lastBlockLine+2 != line || strings.TrimSpace(snap.Line(line-1)) != "" ||
				blockEnd+remove > snap.Len() ||
				snap.Slice(blockEnd, blockEnd+remove) != strings.Repeat("\n", remove) {
				continue
			}
			beforeText = editor.Edit{Start: blockEnd, End: blockEnd + remove}
		}
	}
	if beforeText.End == 0 && afterText.End == 0 {
		return false
	}
	if cmd == editor.Cut {
		ui.Current().Clipboard().SetText(snap.Slice(start, end))
	}
	edits := []editor.Edit{{Start: start, End: end}}
	if beforeText.End > 0 {
		edits = append(edits, beforeText)
	}
	if afterText.End > 0 {
		edits = append(edits, afterText)
	}
	l.st.Buffer.Edit(edits...)
	at := start - (beforeText.End - beforeText.Start)
	l.st.Select(at, at)
	if l.focusEditor != nil {
		l.focusEditor()
	}
	l.st.Refresh()
	return true
}

func (l *liveReader) drawBlockInsertEdge(p *ui.Painter, frame ui.Rect, blockStart int) {
	if l.blockInsert.active && l.blockInsert.blockStart == blockStart {
		y := frame.Y - 1
		if !l.blockInsert.top {
			y = frame.Y + frame.H - 2
		}
		drawLiveBlockInsertLine(p, ui.Rect{X: frame.X, Y: y, W: frame.W, H: 3}, l.ctx.th.Link)
	}
}

func drawLiveBlockInsertLine(p *ui.Painter, bounds ui.Rect, color s.Color) {
	if bounds.W <= 0 {
		return
	}
	inset := min(float32(6), bounds.W/2)
	p.Fill(ui.Rect{X: bounds.X + inset, Y: bounds.Y, W: bounds.W - 2*inset, H: 3}, color, 1.5)
}
