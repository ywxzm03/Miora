package ui

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui/markdown/parser"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

type orderedListKey struct {
	line  int
	depth int
}

type liveOrderedListAnchor struct {
	startNum int
	depth    int
	items    []editor.Pos
}

type liveOrderedListSnapshot struct {
	snap         editor.Snapshot
	anchors      []liveOrderedListAnchor
	directStarts map[orderedListKey]int
}

func (l *liveReader) captureOrderedListStarts(snap editor.Snapshot, fromLine, toLine int, direct bool) liveOrderedListSnapshot {
	l.ensureProjection(snap, fromLine)
	d, baseOff, winFirst, winLast, winSrcLen := l.projection.docView(snap)
	out := liveOrderedListSnapshot{snap: snap}
	if direct {
		out.directStarts = map[orderedListKey]int{}
	}
	lo, hi := max(0, fromLine-1), toLine+1
	for i := 1; i < d.Len(); i++ {
		list := d.Block(i)
		if list.Start >= winSrcLen {
			break
		}
		if list.Kind != parser.List || !list.Ordered {
			continue
		}
		items := renderableListItems(d, snap, i, baseOff)
		if len(items) == 0 {
			continue
		}
		listFirst := snap.LineOf(baseOff + d.Block(items[0]).Start)
		listLast := snap.LineOf(baseOff + max(list.Start, min(list.End, winSrcLen)-1))
		if listFirst > hi || listLast < lo {
			continue
		}
		depth := mdxmd.ListDepth(d, i)
		if direct {
			out.directStarts[orderedListKey{line: listFirst, depth: depth}] = list.Number
			continue
		}
		positions := make([]editor.Pos, len(items))
		for idx, itemIdx := range items {
			positions[idx] = snap.Pos(baseOff + d.Block(itemIdx).Start)
		}
		out.anchors = append(out.anchors, liveOrderedListAnchor{
			startNum: list.Number,
			depth:    depth,
			items:    positions,
		})
	}
	if !direct {
		syntheticLists, _ := l.projection.findSyntheticLists(d, snap, winFirst, winLast, baseOff, winSrcLen)
		if len(syntheticLists) > 0 {
			byDepth := map[int][]editor.Pos{}
			runFrom, runTo := syntheticRunBounds(syntheticLists, snap, fromLine, toLine)
			for ln := runFrom; ln <= runTo; ln++ {
				if info, ok := syntheticLists[ln]; ok && info.ordered {
					byDepth[info.depth] = append(byDepth[info.depth], snap.Pos(info.markerStart))
				}
			}
			for depth, positions := range byDepth {
				out.anchors = append(out.anchors, liveOrderedListAnchor{
					startNum: 1,
					depth:    depth,
					items:    positions,
				})
			}
		}
	}
	return out
}

func renderableListItems(d *parser.Document, snap editor.Snapshot, listIdx, baseOff int) []int {
	var items []int
	for child := range d.Children(listIdx) {
		if d.Block(child).Kind == parser.Item && listItemRenderable(d, snap, child, baseOff) {
			items = append(items, child)
		}
	}
	return items
}

func (l *liveReader) renumberOrderedListsAt(fromLine, toLine int, before liveOrderedListSnapshot) {
	if l.st.ReadOnly {
		return
	}
	snap := l.st.Buffer.Snapshot()
	l.ensureProjection(snap, fromLine)

	preserved := map[orderedListKey]int{}
	preservedLines := map[int]bool{}
	for k, start := range before.directStarts {
		preserved[k] = start
		preservedLines[k.line] = true
	}
	for _, anchor := range before.anchors {
		for _, pos := range anchor.items {
			if newPos, ok := l.st.Buffer.ResolvePosition(before.snap, pos); ok {
				key := orderedListKey{line: newPos.Line, depth: anchor.depth}
				if _, exists := preserved[key]; !exists {
					preserved[key] = anchor.startNum
				}
				preservedLines[newPos.Line] = true
			}
		}
	}

	d, baseOff, winFirst, winLast, winSrcLen := l.projection.docView(snap)
	if repairEdits := collectBrokenOrderedListStartEdits(d, snap, l.st.Buffer, before, baseOff, winSrcLen); len(repairEdits) > 0 {
		if l.applyMappedEdits(repairEdits) {
			snap = l.st.Buffer.Snapshot()
			l.ensureProjection(snap, fromLine)
			d, baseOff, winFirst, winLast, winSrcLen = l.projection.docView(snap)
		}
	}

	syntheticLists, syntheticShifts := l.projection.findSyntheticLists(d, snap, winFirst, winLast, baseOff, winSrcLen)
	if edits := collectOrderedListRenumberEdits(d, snap, fromLine, toLine, preserved, preservedLines, syntheticShifts, baseOff, winSrcLen); len(edits) > 0 {
		if l.applyMappedEdits(edits) {
			snap = l.st.Buffer.Snapshot()
			l.ensureProjection(snap, fromLine)
			d, baseOff, winFirst, winLast, winSrcLen = l.projection.docView(snap)
			syntheticLists, _ = l.projection.findSyntheticLists(d, snap, winFirst, winLast, baseOff, winSrcLen)
		}
	}

	if edits := collectSyntheticOrderedListEdits(syntheticLists, snap, fromLine, toLine); len(edits) > 0 {
		l.applyMappedEdits(edits)
	}
}

// collectBrokenOrderedListStartEdits restores the first surviving item of an
// ordered list to "1" when removing its predecessor left a non-1 marker that
// CommonMark refuses to let interrupt the preceding paragraph.
func collectBrokenOrderedListStartEdits(d *parser.Document, snap editor.Snapshot, buf *editor.Buffer, before liveOrderedListSnapshot, baseOff, winSrcLen int) []editor.Edit {
	if len(before.anchors) == 0 {
		return nil
	}
	recognized := recognizedListLines(d, snap, baseOff, winSrcLen)
	seenLine := map[int]bool{}
	var edits []editor.Edit
	for _, anchor := range before.anchors {
		if anchor.depth == 0 && anchor.startNum != 1 {
			continue
		}
		for _, pos := range anchor.items {
			newPos, ok := buf.ResolvePosition(before.snap, pos)
			if !ok {
				continue
			}
			line := newPos.Line
			if line < 0 || line >= snap.LineCount() {
				continue
			}
			if rec, ok := recognized[line]; ok {
				if rec.depth == anchor.depth {
					break
				}
				continue
			}
			info, ok := parseListMarkerLine(snap, line)
			if !ok || !info.ordered {
				continue
			}
			if anchor.depth == 0 && info.indentBytes != 0 || anchor.depth > 0 && info.indentBytes == 0 {
				continue
			}
			if seenLine[line] {
				break
			}
			seenLine[line] = true
			digitsEnd := info.tokenEnd - 1
			if digitsEnd > info.markerStart && snap.Slice(info.markerStart, digitsEnd) != "1" {
				edits = append(edits, editor.Edit{Start: info.markerStart, End: digitsEnd, Text: "1"})
			}
			break
		}
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	return edits
}

func collectOrderedListRenumberEdits(d *parser.Document, snap editor.Snapshot, fromLine, toLine int, preserved map[orderedListKey]int, preservedLines map[int]bool, syntheticShifts map[int]liveSyntheticListShift, baseOff, winSrcLen int) []editor.Edit {
	src := d.Source()
	var edits []editor.Edit
	for i := 1; i < d.Len(); i++ {
		list := d.Block(i)
		if list.Start >= winSrcLen {
			break
		}
		if list.Kind != parser.List || !list.Ordered {
			continue
		}
		items := renderableListItems(d, snap, i, baseOff)
		if len(items) == 0 {
			continue
		}
		listFirst := snap.LineOf(baseOff + d.Block(items[0]).Start)
		listLast := snap.LineOf(baseOff + max(list.Start, min(list.End, winSrcLen)-1))
		affected := listFirst <= toLine && listLast >= fromLine
		if !affected && list.Parent > 0 && d.Block(list.Parent).Kind == parser.Item {
			parentLine := snap.LineOf(baseOff + d.Block(list.Parent).Start)
			affected = parentLine >= fromLine && parentLine <= toLine
		}
		shift, hasShift := syntheticShifts[i]
		if !affected && hasShift && shift.sourceLine >= fromLine && shift.sourceLine <= toLine {
			affected = true
		}
		if !affected {
			for _, itemIdx := range items {
				if preservedLines[snap.LineOf(baseOff+d.Block(itemIdx).Start)] {
					affected = true
					break
				}
			}
		}
		if !affected {
			continue
		}
		startNum := list.Number
		depth := mdxmd.ListDepth(d, i)
		if hasShift {
			startNum = shift.startNum
		} else if prevStart, ok := preserved[orderedListKey{line: listFirst, depth: depth}]; ok {
			startNum = prevStart
		}
		for idx, itemIdx := range items {
			b := d.Block(itemIdx)
			bEnd := min(b.End, winSrcLen)
			digitsEnd := b.Start
			for digitsEnd < bEnd && src[digitsEnd] >= '0' && src[digitsEnd] <= '9' {
				digitsEnd++
			}
			if digitsEnd == b.Start {
				continue
			}
			want := strconv.Itoa(startNum + idx)
			if src[b.Start:digitsEnd] != want {
				edits = append(edits, editor.Edit{Start: baseOff + b.Start, End: baseOff + digitsEnd, Text: want})
			}
		}
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	return edits
}

func syntheticRunBounds(lists map[int]liveSyntheticList, snap editor.Snapshot, fromLine, toLine int) (int, int) {
	n := snap.LineCount()
	lo := max(0, fromLine)
	hi := min(toLine, n-1)
	for lo > 0 {
		prev := lo - 1
		if _, ok := lists[prev]; ok || strings.TrimSpace(snap.Line(prev)) == "" {
			lo = prev
			continue
		}
		break
	}
	for hi+1 < n {
		next := hi + 1
		if _, ok := lists[next]; ok || strings.TrimSpace(snap.Line(next)) == "" {
			hi = next
			continue
		}
		break
	}
	return lo, hi
}

func collectSyntheticOrderedListEdits(lists map[int]liveSyntheticList, snap editor.Snapshot, fromLine, toLine int) []editor.Edit {
	if len(lists) == 0 {
		return nil
	}
	lo, hi := syntheticRunBounds(lists, snap, fromLine, toLine)
	var edits []editor.Edit
	for line := lo; line <= hi; line++ {
		info, ok := lists[line]
		if !ok || !info.ordered {
			continue
		}
		digitsEnd := info.tokenEnd - 1
		if digitsEnd <= info.markerStart {
			continue
		}
		want := strconv.Itoa(info.ordinal)
		if snap.Slice(info.markerStart, digitsEnd) != want {
			edits = append(edits, editor.Edit{Start: info.markerStart, End: digitsEnd, Text: want})
		}
	}
	return edits
}

func (l *liveReader) applyMappedEdits(edits []editor.Edit) bool {
	if len(edits) == 0 {
		return false
	}
	sel := l.st.Selection()
	anchor := mapOffsetThroughEdits(sel.Anchor, edits)
	head := mapOffsetThroughEdits(sel.Head, edits)
	return l.st.ApplyEdits(edits, anchor, head)
}

func mapOffsetThroughEdits(off int, edits []editor.Edit) int {
	delta := 0
	for _, e := range edits {
		if off < e.Start {
			break
		}
		if off >= e.End {
			delta += len(e.Text) - (e.End - e.Start)
		} else {
			return e.Start + delta + len(e.Text)
		}
	}
	return off + delta
}

func (l *liveReader) linesTouchOrderedList(snap editor.Snapshot, fromLine, toLine int) bool {
	lo, hi := max(0, fromLine-1), min(toLine+1, snap.LineCount()-1)
	for _, mark := range l.projection.markers {
		if !mark.has(markerOrdered) {
			continue
		}
		line := snap.LineOf(mark.Start)
		if line >= lo && line <= hi {
			return true
		}
	}
	for _, list := range l.projection.orderedLists {
		if list.first <= hi && list.last >= lo {
			return true
		}
	}
	return false
}

func parseOrderedMarkerColumns(line string) (markerEnd int, ok bool) {
	contentRel := 0
	if prefix, _, _, quoted := quoteLinePrefix(line); quoted {
		contentRel = len(prefix)
	}
	rest := line[contentRel:]
	indent := leadingIndentLen(rest)
	rest = rest[indent:]
	i := 0
	for i < len(rest) && i < 9 && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	if i == 0 || i+1 >= len(rest) || (rest[i] != '.' && rest[i] != ')') || (rest[i+1] != ' ' && rest[i+1] != '\t') {
		return 0, false
	}
	end := contentRel + indent + i + 1
	for end < len(line) && (line[end] == ' ' || line[end] == '\t') {
		end++
	}
	return end, true
}

// listIndentSelection indents or unindents selected list lines using tabs so
// nested ordered/unordered items always clear parent marker width and renumber.
func (l *liveReader) listIndentSelection(sel editor.Selection, indent bool) bool {
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if l.inCode(start) {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	fromLine, toLine := snap.LineOf(start), snap.LineOf(end)
	if end > start && end == snap.LineStart(toLine) && toLine > fromLine {
		toLine--
	}
	// 快速跳过不含任何列表候选行的选区，避免普通文本按 Tab 触发投影与 AST 构建
	hasCandidate := false
	for ln := fromLine; ln <= toLine; ln++ {
		lineText := snap.Line(ln)
		if _, content, quoted := nestedQuoteLineContent(lineText); quoted {
			lineText = content
		}
		if mayStartList(lineText) {
			hasCandidate = true
			break
		}
	}
	if !hasCandidate {
		return false
	}
	l.ensureProjection(snap, fromLine)
	markersByLine := map[int]liveMarker{}
	for _, mark := range l.projection.markers {
		if !mark.has(markerCaretAfter) || !mark.isList() {
			continue
		}
		ln := snap.LineOf(mark.Start)
		if ln >= fromLine && ln <= toLine {
			markersByLine[ln] = mark
		}
	}
	if len(markersByLine) == 0 {
		return false
	}
	d, baseOff, _, _, _ := l.projection.docView(snap)
	if indent {
		firstMark, ok := markersByLine[fromLine]
		if !ok {
			for ln := fromLine; ln <= toLine; ln++ {
				if m, found := markersByLine[ln]; found {
					firstMark = m
					ok = true
					break
				}
			}
		}
		if ok {
			if firstMark.has(markerSynthetic) && !firstMark.has(markerCanIndent) {
				return true
			}
			ex := l.projection.extraOf(firstMark)
			if !firstMark.has(markerSynthetic) && (ex == nil || !listCanIndent(d, snap, ex.block, baseOff)) {
				return true
			}
		}
	}
	var edits []editor.Edit
	for ln := fromLine; ln <= toLine; ln++ {
		text := snap.Line(ln)
		if strings.TrimSpace(text) == "" {
			continue
		}
		content := snap.LineStart(ln)
		if prefix, _, quoted := nestedQuoteLineContent(text); quoted {
			content += len(prefix)
		}
		if indent {
			edits = append(edits, editor.Edit{Start: content, End: content, Text: "\t"})
			continue
		}
		removeLen := 0
		if mark, ok := markersByLine[ln]; ok {
			removeLen = listUnindentBytes(d, snap, &l.projection, mark, content, baseOff)
		} else if content < snap.LineEnd(ln) && snap.Slice(content, content+1) == "\t" {
			removeLen = 1
		}
		if removeLen > 0 {
			edits = append(edits, editor.Edit{Start: content, End: content + removeLen})
		}
	}
	if len(edits) == 0 {
		return true
	}
	before := l.captureOrderedListStarts(snap, fromLine, toLine, false)
	l.st.Buffer.Transact(func() {
		l.applyMappedEdits(edits)
		if indent {
			l.repairIndentedOrderedStart(fromLine)
		}
		l.renumberOrderedListsAt(fromLine, toLine, before)
	})
	return true
}

func isOrderedListEditCommand(cmd editor.Command) bool {
	switch cmd {
	case editor.Newline,
		editor.Indent, editor.Outdent,
		editor.Backspace, editor.Delete,
		editor.DeleteWordLeft, editor.DeleteWordRight,
		editor.DeleteSubwordLeft, editor.DeleteSubwordRight,
		editor.DeleteToLineStart, editor.DeleteToLineEnd,
		editor.CutToLineEnd, editor.DeleteLine, editor.Cut:
		return true
	}
	return false
}

func (l *liveReader) repairIndentedOrderedStart(line int) {
	snap := l.st.Buffer.Snapshot()
	if line < 0 || line >= snap.LineCount() {
		return
	}
	l.ensureProjection(snap, line)
	d, baseOff, _, _, winSrcLen := l.projection.docView(snap)
	recognized := recognizedListLines(d, snap, baseOff, winSrcLen)
	if _, ok := recognized[line]; ok {
		return
	}
	info, ok := parseListMarkerLine(snap, line)
	if !ok || !info.ordered || info.indentBytes == 0 {
		return
	}
	digitsEnd := info.tokenEnd - 1
	if digitsEnd > info.markerStart && snap.Slice(info.markerStart, digitsEnd) != "1" {
		l.applyMappedEdits([]editor.Edit{{Start: info.markerStart, End: digitsEnd, Text: "1"}})
	}
}

// orderedListInput wraps structural ordered-list edits in a single undo
// transaction and synchronizes the affected list's source numbers.
func (l *liveReader) orderedListInput(ev editor.InputEvent, cmd editor.Command) bool {
	if !l.ready || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	snap := l.st.Buffer.Snapshot()

	if ev.Kind == editor.InputText && ev.Text != "" && !strings.ContainsAny(ev.Text, "\r\n") {
		if l.inCode(start) {
			return false
		}
		line := snap.LineOf(start)
		if snap.LineOf(end) != line {
			return false
		}
		lineStart := snap.LineStart(line)
		// 编辑点远离行首时先仅检查行首前缀，避免长行输入每次拷贝整行字符串
		if start-lineStart >= 64 {
			prefixEnd := min(snap.LineEnd(line), lineStart+64)
			if _, ok := parseOrderedMarkerColumns(snap.Slice(lineStart, prefixEnd)); !ok {
				return false
			}
		}
		lineText := snap.Line(line)
		candidate := lineText[:start-lineStart] + ev.Text + lineText[end-lineStart:]
		markerEnd, ok := parseOrderedMarkerColumns(candidate)
		if !ok {
			return false
		}
		// 触发条件：正在编辑有序标记本身，或向空有序项写入首个非空白字符（促使其从合成项转为正式 AST 列表项）
		editingMarker := start-lineStart < markerEnd
		fillingEmptyItem := false
		if !editingMarker && strings.TrimSpace(ev.Text) != "" {
			if oldEnd, oldOK := parseOrderedMarkerColumns(lineText); oldOK && strings.TrimSpace(lineText[oldEnd:]) == "" {
				fillingEmptyItem = true
			}
		}
		if !editingMarker && !fillingEmptyItem {
			return false
		}
		before := l.captureOrderedListStarts(snap, line, line, false)
		l.st.Buffer.Transact(func() {
			l.st.ReplaceRange(start, end, ev.Text, start+len(ev.Text))
			l.renumberOrderedListsAt(line, line, before)
		})
		return true
	}

	if !isOrderedListEditCommand(cmd) {
		return false
	}
	if cmd == editor.Newline {
		if l.inCode(start) {
			return false
		}
		fromLine, toLine := snap.LineOf(start), snap.LineOf(end)
		if !l.linesTouchOrderedList(snap, fromLine, toLine) {
			return false
		}
		before := l.captureOrderedListStarts(snap, fromLine, toLine, false)
		if sel.Anchor == sel.Head {
			l.markPreserveBlank(snap, fromLine)
		}
		l.st.Buffer.Transact(func() {
			if !l.st.Run(editor.Newline) {
				return
			}
			afterLine := l.st.Buffer.Snapshot().LineOf(l.st.Cursor())
			l.renumberOrderedListsAt(min(fromLine, afterLine), max(toLine, afterLine), before)
		})
		return true
	}

	if cmd == editor.Indent || cmd == editor.Outdent {
		return l.listIndentSelection(sel, cmd == editor.Indent)
	}

	delStart, delEnd := start, end
	lineScoped := false
	switch cmd {
	case editor.DeleteLine:
		fromLine, toLine := snap.LineOf(start), snap.LineOf(end)
		delStart = snap.LineStart(fromLine)
		delEnd = min(snap.Len(), snap.LineEnd(toLine)+1)
		lineScoped = true
	case editor.Cut:
		if sel.Anchor == sel.Head {
			line := snap.LineOf(start)
			delStart = snap.LineStart(line)
			delEnd = min(snap.Len(), snap.LineEnd(line)+1)
			lineScoped = true
		}
	default:
		var ok bool
		delStart, delEnd, ok = l.st.DeletionRange(ev)
		if !ok || delStart >= delEnd {
			return false
		}
	}
	fromLine, toLine := snap.LineOf(delStart), snap.LineOf(delEnd)
	if !l.linesTouchOrderedList(snap, fromLine, toLine) {
		return false
	}
	if !lineScoped && fromLine == toLine {
		markerEnd, ok := parseOrderedMarkerColumns(snap.Line(fromLine))
		lineStart := snap.LineStart(fromLine)
		if !ok || delStart >= lineStart+markerEnd {
			return false
		}
	}
	before := l.captureOrderedListStarts(snap, fromLine, toLine, false)
	l.st.Buffer.Transact(func() {
		if !l.st.Run(cmd) {
			return
		}
		afterLine := l.st.Buffer.Snapshot().LineOf(l.st.Cursor())
		l.renumberOrderedListsAt(min(fromLine, afterLine), max(fromLine, afterLine), before)
	})
	return true
}
