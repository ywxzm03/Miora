package ui

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/ywxzm03/Miora/internal/icons"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/markdownview"
	"github.com/ywxzm03/Miora/internal/settings"
)

const (
	liveBlankLineHeight float32 = 0.45
	liveQuoteGapHeight  float32 = 0.42
	// 压到实际渲染为 0 的极小行高，避免块前输入或删除文字时推动块
	liveCollapsedLineHeight    float32 = 0.001
	liveQuoteRailExtend        float32 = 2
	liveQuoteRailOpticalOffset float32 = 1.5
	liveBlockDragSlop          float32 = 3
	liveQuoteDoubleDeleteDelay         = 500 * time.Millisecond
)

type liveQuoteDeletePress struct {
	key     ui.Key
	head    int
	version uint64
	at      time.Time
}

type liveReader struct {
	st                   *editor.State
	projection           liveProjection
	docIndex             liveDocIndex
	ctx                  *previewRenderCtx
	version              uint64
	ready                bool
	line                 int
	cell                 liveRange
	grid                 []liveGridRow
	codes                []liveCode
	tableWidth           float32
	tableScrollDrag      liveTableScrollDrag
	tableCellSel         liveTableCellSelection
	tableGoal            liveTableGoal
	tableMotion          *liveTableMotion
	imageMotion          *liveImageMotion
	imageDeleteGen       *ui.Signal[uint64]
	blockInsert          liveBlockInsert
	blockInsertGen       *ui.Signal[uint64]
	blockSeparators      []liveBlockSeparator
	blockSeparatorSnap   editor.Snapshot
	tableDelete          liveTableDeletePress
	emptyCodeDelete      liveEmptyCodeDelete
	quoteDelete          liveQuoteDeletePress
	blockSelection       liveBlockSelection
	blockSelectionGen    *ui.Signal[uint64]
	blockDeleteLanding   liveBlockDeleteLanding
	editingImage         liveEditingImage
	autoEditMath         liveAutoEditMath
	typingFormat         liveFormatKind
	typingFormatExit     int // 光标处关闭格式的位置，按 1 起算
	blockLine            int
	lineLayout           liveLineLayout
	codeBgScratch        []editor.TextBackground
	blocks               []editor.Block
	blankSeparators      []int
	preserveBlank        bool
	preserveBlankFrom    int
	preserveBlankVersion uint64
	quoteExitLine        int
	quoteExitVersion     uint64
	deferVersion         uint64
	flushDeferred        func()
	drag                 liveBlockDrag
	dragSignal           *ui.Signal[uint64]
	mediaLoadGen         uint64
	getSettings          func() settings.Settings
	focusEditor          func()
}

type liveEditingImage struct {
	active bool
	line   int
}

type liveAutoEditMath struct {
	active  bool
	version uint64
	start   int
}

func (l *liveReader) isEditingImageLine(line int) bool {
	return l.editingImage.active && l.editingImage.line == line
}

type liveBlockDrag struct {
	active     bool
	quote      bool
	from       liveLines
	fromOffset int
	targetLine int
	pressY     float32
	windowTop  float32
	version    uint64
}

func newLiveReader(st *editor.State, ctx *previewRenderCtx) *liveReader {
	ctx.onMediaLoad = st.Refresh
	return &liveReader{
		st:         st,
		projection: liveProjection{doc: parser.New(mdxmd.PreviewExtensions)},
		ctx:        ctx,
	}
}

func (l *liveReader) applyTypography(c *ui.Context, gen settings.GeneralConfig) {
	gen = gen.Normalized()
	l.ctx.th.Font = gen.FontFamily
	l.ctx.th.FontSize = float32(gen.FontSize)
	l.ctx.th.LineHeight = gen.LineHeight
	l.docIndex.baseStylesReady = false
	l.ready = false
	l.update(c, l.st.Buffer.Snapshot(), l.st.Selection().Head)
	l.st.Refresh()
}

// ensureProjection 按文档规模选择全量投影或大文档视窗投影
func (l *liveReader) ensureProjection(snap editor.Snapshot, focusLine int) {
	if snap.LineCount() > liveWindowThreshold {
		if !l.docIndex.baseStylesReady {
			idx := buildLiveDocIndex(snap, l.ctx.th, l.st)
			l.docIndex = idx
			l.docIndex.baseStylesReady = true
		} else if delta := snap.LineCount() - l.docIndex.lineCount; delta != 0 {
			l.docIndex.shiftLines(focusLine, delta)
		}
		visFirst, visLast := l.st.VisibleLines()
		winFirst, winLast := computeLiveWindow(snap, &l.docIndex, focusLine, visFirst, visLast)
		l.projection.readWindow(snap, winFirst, winLast, l.docIndex.contentLines, l.docIndex.refDefs)
		return
	}
	l.docIndex = liveDocIndex{}
	l.projection.read(snap)
}

// followLink opens the link whose source a Cmd+click landed on.
func (l *liveReader) followLink(off int) {
	for _, link := range l.projection.links {
		if link.containsCaret(off) {
			if l.ctx.onLink != nil {
				l.ctx.onLink(link.dest)
			}
			return
		}
	}
}

// linkPointer opens the link under a Cmd+click without moving the caret,
// so the link source stays hidden; plain clicks only move the caret.
func (l *liveReader) linkPointer(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputPointerDown || ev.Button != 0 || ev.Mods != ui.Cmd || ev.Clicks != 1 {
		return false
	}
	off, ok := l.st.OffsetAt(ui.Point{X: ev.X, Y: ev.Y})
	if !ok {
		return false
	}
	for _, link := range l.projection.links {
		if link.containsCaret(off) {
			if l.ctx.onLink != nil {
				l.ctx.onLink(link.dest)
			}
			return true
		}
	}
	return false
}

// listIndent indents a list item with Tab when the caret sits at its marker,
// and unindents it with Shift+Tab or Backspace there.
func (l *liveReader) listIndent(ev editor.InputEvent) bool {
	if l.st.ReadOnly || ev.Kind != editor.InputKeyDown || len(l.st.Selections()) != 1 {
		return false
	}
	indent := ev.Key == ui.KeyTab && ev.Mods == 0
	shiftUnindent := ev.Key == ui.KeyTab && ev.Mods == ui.Shift
	backspaceUnindent := ev.Key == ui.KeyBackspace && ev.Mods == 0
	if !indent && !shiftUnindent && !backspaceUnindent {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		if indent || shiftUnindent {
			return l.listIndentSelection(sel, indent)
		}
		return false
	}
	head := sel.Head
	snap := l.st.Buffer.Snapshot()
	caretLine := snap.LineOf(head)
	// 非列表行直接短路返回，避免普通退格触发投影重建或全表扫描
	lineText := snap.Line(caretLine)
	if _, content, quoted := nestedQuoteLineContent(lineText); quoted {
		lineText = content
	}
	if !mayStartList(lineText) {
		return false
	}
	l.ensureProjection(snap, caretLine)
	lineStart := snap.LineStart(caretLine)
	lineEnd := snap.LineEnd(caretLine)
	markers := l.projection.markers
	startIdx := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= lineStart })
	for _, mark := range markers[startIdx:] {
		if mark.Start > lineEnd {
			break
		}
		if !mark.has(markerCaretAfter) || !mark.isList() {
			continue
		}
		line := snap.LineOf(mark.Start)
		if line != caretLine {
			continue
		}
		start := snap.LineStart(line)
		content := start
		if prefix, _, quoted := nestedQuoteLineContent(snap.Line(line)); quoted {
			content += len(prefix)
		}
		if backspaceUnindent && head != mark.End {
			continue
		}
		d, baseOff, _, _, _ := l.projection.docView(snap)
		ex := l.projection.extraOf(mark)
		if indent {
			if mark.has(markerSynthetic) && !mark.has(markerCanIndent) {
				return true
			}
			if !mark.has(markerSynthetic) && (ex == nil || !listCanIndent(d, snap, ex.block, baseOff)) {
				return true
			}
			edits := []editor.Edit{{Start: content, End: content, Text: "\t"}}
			end := max(head, mark.End) + 1
			// A new nested ordered list must start at 1, or its number
			// cannot interrupt the item above it and stays text.
			if mark.has(markerOrdered) && (mark.has(markerSynthetic) || (ex != nil && listStartsNewNested(d, snap, ex.block, baseOff))) {
				digitsEnd := mark.Start
				for digitsEnd < mark.End && snap.Slice(digitsEnd, digitsEnd+1) != "." && snap.Slice(digitsEnd, digitsEnd+1) != ")" {
					digitsEnd++
				}
				if num := snap.Slice(mark.Start, digitsEnd); num != "1" {
					edits = append(edits, editor.Edit{Start: mark.Start, End: digitsEnd, Text: "1"})
					if end-1 >= digitsEnd {
						end += 1 - (digitsEnd - mark.Start)
					}
				}
			}
			before := l.captureOrderedListStarts(snap, line, line, false)
			l.st.Buffer.Transact(func() {
				l.st.ApplyEdits(edits, end, end)
				l.renumberOrderedListsAt(line, line, before)
			})
			return true
		}
		removeLen := listUnindentBytes(d, snap, &l.projection, mark, content, baseOff)
		if removeLen > 0 {
			edits := []editor.Edit{{Start: content, End: content + removeLen}}
			end := max(content, head-removeLen)
			if mark.has(markerOrdered) {
				num := 0
				if ex != nil {
					num = ex.unindentNum
					if !mark.has(markerSynthetic) {
						num = listUnindentNumber(d, ex.block)
					}
				}
				if num > 0 {
					digitsEnd := mark.Start
					for digitsEnd < mark.End && snap.Slice(digitsEnd, digitsEnd+1) != "." && snap.Slice(digitsEnd, digitsEnd+1) != ")" {
						digitsEnd++
					}
					text := strconv.Itoa(num)
					if got := snap.Slice(mark.Start, digitsEnd); got != text {
						edits = append(edits, editor.Edit{Start: mark.Start, End: digitsEnd, Text: text})
						if head >= digitsEnd {
							end += len(text) - (digitsEnd - mark.Start)
						}
					}
				}
			}
			before := l.captureOrderedListStarts(snap, line, line, false)
			l.st.Buffer.Transact(func() {
				l.st.ApplyEdits(edits, end, end)
				l.renumberOrderedListsAt(line, line, before)
			})
			return true
		}
		return shiftUnindent
	}
	return false
}

func listUnindentBytes(d *parser.Document, snap editor.Snapshot, p *liveProjection, mark liveMarker, content, baseOff int) int {
	if content >= mark.Start || content >= snap.Len() {
		return 0
	}
	if snap.Slice(content, content+1) == "\t" {
		return 1
	}
	ex := p.extraOf(mark)
	if ex == nil || ex.depth <= 0 {
		return 0
	}
	// Space-indented nested list: remove the indentation added beyond the parent list item.
	parentIndent := 0
	if mark.has(markerSynthetic) {
		parentIndent = ex.parentIndent
	} else if ex.block > 0 {
		if list := d.Block(d.Block(ex.block).Parent); list.Parent > 0 {
			if parentItem := d.Block(list.Parent); parentItem.Kind == parser.Item {
				pStart := baseOff + parentItem.Start
				pLine := snap.LineOf(pStart)
				pContent := snap.LineStart(pLine)
				if prefix, _, quoted := nestedQuoteLineContent(snap.Line(pLine)); quoted {
					pContent += len(prefix)
				}
				parentIndent = max(0, pStart-pContent)
			}
		}
	}
	avail := mark.Start - content
	if delta := avail - parentIndent; delta > 0 && delta <= avail {
		return delta
	}
	return min(avail, 2)
}

// headingHashRange returns the accepted caret range at a heading's start,
// the end of its hidden heading prefix, and the first visible content.
func (l *liveReader) headingHashRange(snap editor.Snapshot, line int) (start, prefixEnd, visible int, ok bool) {
	text := snap.Line(line)
	content := 0
	if prefix, _, _, quoted := quoteLinePrefix(text); quoted {
		content = len(prefix)
	}
	start = snap.LineStart(line) + content
	indent := 0
	for content+indent < len(text) && indent < 3 && text[content+indent] == ' ' {
		indent++
	}
	content += indent
	if content >= len(text) || text[content] != '#' {
		return 0, 0, 0, false
	}
	prefix := liveHeadingPrefix(text[content:])
	if prefix == 0 {
		return 0, 0, 0, false
	}
	prefixEnd = snap.LineStart(line) + content + prefix
	visible = prefixEnd
	for {
		advanced := false
		for _, mark := range l.projection.markers {
			if mark.Start == visible && mark.End > mark.Start &&
				!mark.has(markerHasText) {
				visible = mark.End
				advanced = true
				break
			}
		}
		if !advanced {
			break
		}
	}
	return start, prefixEnd, visible, true
}

// deleteHeadingHash removes a heading's indent and # prefix in one Delete
// so it becomes an unindented paragraph without deleting inline text.
func (l *liveReader) deleteHeadingHash() bool {
	if !l.ready || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	start, prefixEnd, visible, ok := l.headingHashRange(snap, line)
	if !ok || sel.Head < start || sel.Head > visible {
		return false
	}
	next := visible - (prefixEnd - start)
	l.st.ReplaceRange(start, prefixEnd, "", next)
	return true
}

func (l *liveReader) deleteQuoteAtCaret(ev editor.InputEvent, previous liveQuoteDeletePress) bool {
	if !l.ready || l.st.ReadOnly || len(l.projection.quotes) == 0 || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	quote, quoted := l.projection.quoteAt(line)
	if !quoted {
		return false
	}
	lineText := snap.Line(line)
	prefix, depth, content, ok := quoteLinePrefixLimit(lineText, quote.depth)
	if !ok || strings.TrimSpace(content) == "" {
		return false
	}
	lineStart := snap.LineStart(line)
	prefixEnd := lineStart + len(prefix)
	caretOffset := sel.Head
	if caretOffset != prefixEnd {
		if ev.Key != ui.KeyBackspace {
			return false
		}
		visible := prefixEnd
		for {
			advanced := false
			for _, mark := range l.projection.markers {
				if mark.has(markerInline) && mark.Start == visible && mark.End > mark.Start && !mark.has(markerHasText) {
					visible = mark.End
					advanced = true
					break
				}
			}
			if !advanced {
				break
			}
		}
		if caretOffset < prefixEnd || caretOffset > visible {
			return false
		}
	}

	// 引用块非首行：合并回引用块上一行
	if line > quote.first {
		if quote.alert != parser.NoAlert && line-1 == quote.first {
			return true
		}
		if l.tableRowAt(line-1) >= 0 || l.inCode(snap.LineStart(line-1)) || l.renderedBlockEndsAt(snap, line-1) {
			return true
		}
		prevEnd := snap.LineEnd(line - 1)
		sep := ""
		if prevPrefix, _, prevContent, prevOK := quoteLinePrefix(snap.Line(line - 1)); prevOK &&
			strings.TrimSpace(prevContent) == "" && prevPrefix[len(prevPrefix)-1] == '>' {
			sep = " "
		}
		nextCaret := prevEnd + len(sep) + (caretOffset - prefixEnd)
		return l.st.ReplaceRange(prevEnd, prefixEnd, sep, nextCaret)
	}

	// 引用块首行：需快速两次删除才移除引用标记并保留正文
	if ev.Repeat {
		return true
	}
	now := ev.Time
	if now.IsZero() {
		now = time.Now()
	}
	if previous.key == ev.Key && previous.head == sel.Head &&
		previous.version == snap.Version() && now.Sub(previous.at) <= liveQuoteDoubleDeleteDelay {
		removeStart := lineStart
		if depth > 1 {
			if outer, _, _, hasOuter := quoteLinePrefixLimit(lineText, depth-1); hasOuter {
				removeStart = lineStart + len(outer)
			}
		}
		nextCaret := caretOffset - (prefixEnd - removeStart)
		return l.st.ReplaceRange(removeStart, prefixEnd, "", nextCaret)
	}
	l.quoteDelete = liveQuoteDeletePress{key: ev.Key, head: sel.Head, version: snap.Version(), at: now}
	return true
}

// moveAcrossInlineMarker steps over a hidden delimiter so editing at a
// formatted span's edge never deletes the Markdown syntax itself.
func (l *liveReader) moveAcrossInlineMarker(ev editor.InputEvent) bool {
	if len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	markers := l.projection.markers
	if len(markers) == 0 {
		return false
	}
	if ev.Key == ui.KeyDelete {
		// 仅扫描可能覆盖或起于 sel.Head 的标记区间
		i := sort.Search(len(markers), func(i int) bool { return markers[i].Start > sel.Head })
		for j := i - 1; j >= 0 && markers[j].Start == sel.Head; j-- {
			mark := markers[j]
			if !mark.has(markerInline) {
				continue
			}
			if mark.has(markerImage) && sel.Head < mark.End {
				l.st.Select(mark.Start, mark.End)
				l.st.Run(editor.Delete)
				return true
			}
			if !mark.has(markerImage) {
				l.st.Select(mark.End, mark.End)
				l.st.Run(editor.Delete)
				return true
			}
		}
		// 图片标记可能起点在 sel.Head 之前且覆盖 sel.Head
		for j := i - 1; j >= 0; j-- {
			mark := markers[j]
			if mark.Start < sel.Head && mark.has(markerInline) && mark.has(markerImage) && sel.Head < mark.End {
				l.st.Select(mark.Start, mark.End)
				l.st.Run(editor.Delete)
				return true
			}
			if sel.Head-mark.Start > 512 {
				break
			}
		}
		return false
	}
	if ev.Key == ui.KeyBackspace {
		snap := l.st.Buffer.Snapshot()
		minStart := snap.LineStart(max(0, snap.LineOf(sel.Head)-1))
		i := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= sel.Head })
		for j := i - 1; j >= 0 && markers[j].Start >= minStart; j-- {
			mark := markers[j]
			if !mark.has(markerInline) {
				continue
			}
			if mark.has(markerImage) {
				if mark.Start < sel.Head && sel.Head <= mark.End {
					l.st.Select(mark.Start, mark.End)
					l.st.Run(editor.Delete)
					return true
				}
				continue
			}
			if mark.End == sel.Head {
				l.st.Select(mark.Start, mark.Start)
				l.st.Run(editor.Backspace)
				return true
			}
		}
	}
	return false
}

func isInlineDelimiterByte(b byte) bool {
	switch b {
	case '*', '_', '`', '~', '[', ']', '$', '<', '>':
		return true
	}
	return false
}

// deleteInlineSyntax removes a formatted span's delimiters when deleting
// its rendered text would leave them empty.
func (l *liveReader) deleteInlineSyntax(ev editor.InputEvent) bool {
	if !l.ready || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	cmd := l.st.InputCommand(ev)
	switch cmd {
	case editor.Backspace, editor.Delete, editor.DeleteWordLeft, editor.DeleteWordRight,
		editor.DeleteSubwordLeft, editor.DeleteSubwordRight, editor.DeleteToLineStart, editor.DeleteToLineEnd:
	default:
		return false
	}
	start, end, ok := l.st.DeletionRange(ev)
	if !ok || start >= end {
		return false
	}
	// 单字符删除且两侧均非行内语法定界符时不可能删空格式化区间，避免打断延迟投影
	if end-start <= utf8.UTFMax {
		snap := l.st.Buffer.Snapshot()
		beforePos := start - 1
		if beforePos > 0 && snap.Slice(beforePos, beforePos+1)[0] == ' ' {
			beforePos--
		}
		afterPos := end
		if afterPos+1 < snap.Len() && snap.Slice(afterPos, afterPos+1)[0] == ' ' {
			afterPos++
		}
		beforeDelim := beforePos >= 0 && isInlineDelimiterByte(snap.Slice(beforePos, beforePos+1)[0])
		afterDelim := afterPos < snap.Len() && isInlineDelimiterByte(snap.Slice(afterPos, afterPos+1)[0])
		if !beforeDelim || !afterDelim {
			return false
		}
	}
	l.syncProjection()
	fullStart, fullEnd := l.expandInlineDeletion(start, end)
	if fullStart == start && fullEnd == end {
		return false
	}
	l.st.Select(fullStart, fullEnd)
	return l.st.Run(cmd)
}

func (l *liveReader) syncProjection() {
	snap := l.st.Buffer.Snapshot()
	l.ensureProjection(snap, snap.LineOf(l.st.Selection().Head))
}

func (l *liveReader) expandInlineDeletion(start, end int) (int, int) {
	for {
		changed := false
		for _, span := range l.projection.inlineSyntax {
			if start <= span.full.start && span.full.end <= end {
				continue
			}
			if start <= span.content.start && end >= span.content.end {
				if span.full.start < start {
					start = span.full.start
				}
				if span.full.end > end {
					end = span.full.end
				}
				changed = true
			}
		}
		if !changed {
			return start, end
		}
	}
}

func (l *liveReader) protectMarkerBoundary(ev editor.InputEvent) bool {
	if len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	markers := l.projection.markers
	if ev.Key == ui.KeyDelete {
		i := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= sel.Head })
		for ; i < len(markers) && markers[i].Start == sel.Head; i++ {
			if !markers[i].has(markerCaretAfter) {
				return true
			}
		}
		return false
	}
	if ev.Key == ui.KeyBackspace {
		snap := l.st.Buffer.Snapshot()
		minStart := snap.LineStart(max(0, snap.LineOf(sel.Head)-1))
		i := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= sel.Head })
		for j := i - 1; j >= 0 && markers[j].Start >= minStart; j-- {
			if !markers[j].has(markerCaretAfter) && markers[j].End == sel.Head {
				return true
			}
		}
	}
	return false
}

func liveBottomPadding(last int) editor.Block {
	return editor.Block{
		Line:       last,
		Height:     readerBottomPadding,
		ContentKey: "bottom-pad",
		Content: func(el ui.Element, _ editor.Block) {
			el.Style(s.Height(readerBottomPadding))
		},
	}
}

func (l *liveReader) detach() {
	l.st.SetReplacements(nil)
	l.st.SetLineStyles(nil)
	l.st.SetBlocks([]editor.Block{liveBottomPadding(l.st.Buffer.LineCount() - 1)})
	l.st.SetTextBackgrounds(nil)
	l.st.CursorTextHeight = false
	l.st.ReleaseRenderCache()
	l.st.Refresh()
	l.ready = false
	l.projection = liveProjection{}
	l.docIndex = liveDocIndex{}
	l.grid, l.blocks = nil, nil
	l.lineLayout = liveLineLayout{}
	l.codeBgScratch = nil
	l.blankSeparators = nil
	l.preserveBlank = false
	l.quoteExitLine = 0
	l.quoteExitVersion = 0
	l.codes = nil
	l.tableWidth = 0
	l.tableScrollDrag = liveTableScrollDrag{}
	l.tableCellSel = liveTableCellSelection{}
	l.tableGoal = liveTableGoal{}
	l.blockInsert = liveBlockInsert{}
	l.blockSeparators = nil
	l.blockSeparatorSnap = editor.Snapshot{}
	l.tableDelete = liveTableDeletePress{}
	l.emptyCodeDelete = liveEmptyCodeDelete{}
	l.quoteDelete = liveQuoteDeletePress{}
	l.blockSelection = liveBlockSelection{}
	l.blockDeleteLanding = liveBlockDeleteLanding{}
	l.editingImage = liveEditingImage{}
	l.autoEditMath = liveAutoEditMath{}
	l.typingFormat = liveFormatNone
	l.typingFormatExit = 0
	l.drag = liveBlockDrag{}
	l.dragSignal = nil
	l.flushDeferred = nil
	l.ctx.refDefs = ""
}

func (l *liveReader) update(c *ui.Context, snap editor.Snapshot, head int) {
	l.settleBlockInsert(snap, head)
	changed := !l.ready || snap.Version() != l.version
	if changed {
		if len(l.blockSeparators) != 0 {
			l.reconcileBlockSeparators(snap)
		}
		l.blockDeleteLanding.reconcile(snap)
	}
	textWidth := l.st.TextWidth()
	widthChanged := !l.ready || textWidth < l.tableWidth-0.5 || textWidth > l.tableWidth+0.5
	pendingFrom, pendingTo := -1, -1
	if l.preserveBlank {
		if snap.Version() != l.preserveBlankVersion {
			pendingFrom, pendingTo = l.preserveBlankFrom, snap.LineOf(head)
			if pendingFrom > pendingTo {
				pendingFrom, pendingTo = pendingTo, pendingFrom
			}
		}
		l.preserveBlank = false
	}
	line := snap.LineOf(head)
	visFirst, visLast := l.st.VisibleLines()
	useWindow := snap.LineCount() > liveWindowThreshold
	windowMoved := useWindow && (!l.projection.windowed || !l.projection.windowCovers(visFirst, visLast, line, snap.LineCount()))
	reproject := changed || windowMoved || (!useWindow && l.projection.windowed)
	if reproject {
		l.ensureProjection(snap, line)
		l.readCodeBlocks(snap)
		l.st.SetTextBackgrounds(l.codeBackgrounds())
		l.version, l.ready = snap.Version(), true
		l.ctx.refDefs = l.projection.refDefs
	}
	if reproject || widthChanged {
		l.tableWidth = textWidth
		l.grid = l.layoutTables(c, snap, l.tableWidth, !widthChanged)
		l.prepareTableMotion(c, snap)
		l.prepareImageDeleteMotion(c, snap)
	}
	if sel := l.st.Selection(); sel.Anchor == sel.Head && len(l.st.Selections()) == 1 {
		if at, ok := l.clampTableCaret(snap, head); ok && at != head {
			c.Post(func() { l.st.Select(at, at) })
			head = at
		}
	}
	line = snap.LineOf(head)
	editingImageChanged := false
	if l.editingImage.active && line != l.editingImage.line {
		l.editingImage = liveEditingImage{}
		editingImageChanged = true
	}
	cell := l.cellAt(head)
	if !reproject && !widthChanged && !editingImageChanged && line == l.line && cell == l.cell {
		return
	}
	l.line, l.cell = line, cell

	styles, extraRepls := l.layoutLineStyles(snap, line, pendingFrom, pendingTo, nil)
	styles, extraRepls, blocks, blockLine := l.layoutBlocks(snap, line, styles, extraRepls)
	l.blocks = append(blocks, liveBottomPadding(snap.LineCount()-1))
	l.setTableMotionStyles(styles)
	hint := len(l.projection.markers) + len(extraRepls) + len(l.grid)*4
	l.st.SetReplacementsIter(hint, func(yield func(editor.Replacement)) {
		l.emitTableReplacements(cell, yield)
		l.emitMarkerReplacements(snap, yield)
		for _, rep := range extraRepls {
			yield(rep)
		}
	})
	// 光标移动时保留图片控件，避免双击被拆成两次单击
	if reproject || widthChanged || editingImageChanged {
		l.setTableMotionBlocks()
	}
	l.blockLine = blockLine
	// 只读态（未持有热 AST）下立即释放大临时缓冲，避免未编辑文档长期占着双份切片
	if l.projection.doc == nil {
		l.releaseIdleScratch()
	}
}

func (l *liveReader) releaseIdleScratch() {
	const maxRetainedScratch = 1024
	if cap(l.lineLayout.styles) > maxRetainedScratch || cap(l.lineLayout.index) > maxRetainedScratch {
		l.lineLayout = liveLineLayout{}
	}
	if cap(l.codeBgScratch) > maxRetainedScratch {
		l.codeBgScratch = nil
	}
	l.st.ReleaseScratch()
}

func (b liveBlock) isHTMLTable() bool {
	return b.kind == parser.HTMLBlock && strings.HasPrefix(strings.ToLower(strings.TrimSpace(b.text)), "<table")
}

func (l *liveReader) codeBackgrounds() []editor.TextBackground {
	if len(l.projection.codeSpans) == 0 {
		return nil
	}
	out := slices.Grow(l.codeBgScratch[:0], len(l.projection.codeSpans))
	for _, span := range l.projection.codeSpans {
		out = append(out, editor.TextBackground{
			Start:  span.inner.start,
			End:    span.inner.end,
			Color:  l.ctx.th.CodeBackground,
			Radius: 4,
			PadX:   2,
			PadY:   1.5,
		})
	}
	l.codeBgScratch = out
	return out
}

func (l *liveReader) opaqueBlockAt(snap editor.Snapshot, at int) bool {
	for _, block := range l.projection.blocks {
		if len(block.images.Items) > 0 {
			continue
		}
		startLine, lastLine := snap.LineOf(block.start), snap.LineOf(block.end)
		if block.kind == parser.CodeBlock {
			if _, live := l.codeAtLine(startLine); live {
				continue
			}
		}
		first, after := snap.LineStart(startLine), snap.LineStart(lastLine+1)
		if at >= first && at < max(after, block.end) {
			return true
		}
		if lastLine == snap.LineCount()-1 && at == snap.Len() && at >= first {
			return true
		}
	}
	return false
}

func (l *liveReader) inCode(at int) bool {
	for _, r := range l.projection.fences {
		if r.contains(at) {
			return true
		}
	}
	return false
}

func (l *liveReader) textColor(line int, fallback s.Color) s.Color {
	if _, quoted := l.projection.quoteAt(line); quoted {
		return l.ctx.th.QuoteText
	}
	return fallback
}

func (l *liveReader) renderBlock(b liveBlock, current editor.Block) {
	if len(b.images.Items) > 0 {
		l.renderLiveImages(b, current)
		return
	}
	if b.kind == parser.MathBlock {
		l.renderLiveMathBlock(b, current)
		return
	}
	if b.kind == parser.CodeBlock {
		if diagram, ok := extractMermaidBlockSource(b.text); ok {
			l.renderLiveMermaidBlock(b, diagram, current)
			return
		}
	}
	ctx := l.ctx.nestedDocument()
	src := mdxmd.NormalizePreviewMarkdown(b.text)
	if b.kind == parser.CodeBlock && !strings.HasPrefix(strings.TrimSpace(src), "```") && !strings.HasPrefix(strings.TrimSpace(src), "~~~") {
		src = "    " + src
	}
	if ctx.refDefs != "" && strings.Contains(src, "[") {
		src += "\n\n" + ctx.refDefs
	}
	v := markdown.View(src, buildPreviewMarkdownOptions(&ctx))
	v.Style(s.Width(s.Fill), s.LetterSpacing(markdownLetterSpacing))
}

func (l *liveReader) orderedListReplacement(rep editor.Replacement, line int, label string) editor.Replacement {
	textStyle := s.Of(
		s.Font(l.ctx.th.Font),
		s.FontSize(l.ctx.th.FontSize),
		s.FontWeight(s.Regular),
		s.LineHeight(1),
	)
	width := max(float32(20), ui.ShapeText(label, textStyle, 0).Width+6)
	color := l.textColor(line, appPalette.TextPrimary)
	rep.ContentKey = fmt.Sprintf("ol:%s:%v:%.2f", label, color, l.ctx.th.FontSize)
	return l.listReplacement(rep, l10n.F("拖动有序列表项 %s", label), width, 20, 6, func(badge ui.Element) {
		badge.Children(func() {
			ui.Text(label).Style(textStyle, s.TextColor(color)).Unselectable()
		})
	})
}

func (l *liveReader) unorderedListReplacement(rep editor.Replacement, line int, depth int) editor.Replacement {
	color := l.textColor(line, appPalette.TextPrimary)
	rep.ContentKey = fmt.Sprintf("ul:%d:%v", depth, color)
	return l.listReplacement(rep, l10n.T("拖动无序列表项"), 20, 20, 10, func(badge ui.Element) {
		badge.Children(func() {
			listBulletDotView(depth, color)
		})
	})
}

func (l *liveReader) taskListReplacement(rep editor.Replacement, task parser.Task, taskOffset int) editor.Replacement {
	const boxSize float32 = 22
	rep.Text = ""
	rep.Width = boxSize + 4
	rep.AccessWidth = boxSize
	rep.Label = l10n.T("任务列表项")
	rep.Interactive = true
	rep.CaretAfter = true
	relOffset := taskOffset - rep.Start
	rep.ContentKey = fmt.Sprintf("task:%d:%t", relOffset, l.st.ReadOnly)
	rep.Content = func(el ui.Element, current editor.Replacement) {
		liveOffset := func() (int, bool) {
			start, _, ok := current.Current()
			if !ok {
				return 0, false
			}
			return start + relOffset, true
		}
		isChecked := func() bool {
			_ = l.st.Version()
			offset, ok := liveOffset()
			if !ok {
				return task == parser.Checked
			}
			snap := l.st.Buffer.Snapshot()
			if offset >= 0 && offset+1 <= snap.Len() {
				ch := snap.Slice(offset, offset+1)
				return ch == "x" || ch == "X"
			}
			return task == parser.Checked
		}
		boxStyle := s.Of(
			s.Width(boxSize),
			s.Height(boxSize),
			s.NoShrink(true),
			s.Radius(5),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorDefault),
		)
		if !l.st.ReadOnly {
			boxStyle = s.Of(boxStyle, s.Hover(s.Background(appPalette.HoverBg)))
		}
		el.Role(ui.RoleCheckBox).Label(l10n.T("任务列表项")).Checked(isChecked).ReadOnly(l.st.ReadOnly).KeepFocus().
			Style(s.Justify(s.Center), s.Align(s.Start)).
			OnClick(func() {
				if offset, ok := liveOffset(); ok {
					l.toggleTaskCheckbox(offset)
				}
			}).
			Children(func() {
				ui.Box().Style(boxStyle).Children(func() {
					ui.Dynamic(func() {
						listTaskCheckboxBox(l.ctx.th, boxSize, isChecked(), false)
					})
				})
			})
	}
	return rep
}

func (l *liveReader) toggleTaskCheckbox(offset int) {
	if l.st.ReadOnly || offset <= 0 {
		return
	}
	snap := l.st.Buffer.Snapshot()
	if offset+1 >= snap.Len() || snap.Slice(offset-1, offset) != "[" || snap.Slice(offset+1, offset+2) != "]" {
		return
	}
	var next string
	switch snap.Slice(offset, offset+1) {
	case " ":
		next = "x"
	case "x", "X":
		next = " "
	default:
		return
	}
	scroll := l.st.ScrollY()
	sel := l.st.Selection()
	l.st.ApplyEdits([]editor.Edit{{Start: offset, End: offset + 1, Text: next}}, sel.Anchor, sel.Head)
	l.st.SetScrollY(scroll)
	l.st.Refresh()
}

func (l *liveReader) listReplacement(rep editor.Replacement, label string, width, height, radius float32, draw func(ui.Element)) editor.Replacement {
	rep.Text = ""
	rep.Width = width + 8
	rep.AccessWidth = width
	rep.Label = label
	rep.Interactive = true
	rep.CaretAfter = true
	rep.Content = func(el ui.Element, current editor.Replacement) {
		el.Role(ui.RoleButton).KeepFocus().Style(s.Justify(s.Center)).OnPointer(func(ev ui.PointerEvent) {
			start, end, ok := current.Current()
			if !ok {
				return
			}
			curLine := l.st.Buffer.Snapshot().LineOf(start)
			l.dragHandlePointer(liveLines{curLine, curLine}, end, ev)
		}).Children(func() {
			badge := ui.Box().Style(
				s.Width(width),
				s.Height(height),
				s.NoShrink(true),
				s.Radius(radius),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorDefault),
				s.Hover(s.Background(ld("#E4E4E4", "#333333"))),
			)
			if draw != nil {
				draw(badge)
			}
		})
	}
	return rep
}

func (l *liveReader) definitionListReplacement(rep editor.Replacement) editor.Replacement {
	rep.Text = ""
	rep.Width = 22
	rep.AccessWidth = 16
	rep.CaretAfter = true
	rep.ContentKey = "def-bar"
	rep.Content = func(el ui.Element, _ editor.Replacement) {
		el.Style(
			s.Width(22),
			s.Height(20),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Box().Style(
				s.Width(2.5),
				s.Height(11),
				s.Radius(1.25),
				s.Background(l.ctx.th.QuoteBar),
			)
		})
	}
	return rep
}

func (l *liveReader) footnoteLabelReplacement(rep editor.Replacement, label string) editor.Replacement {
	textStyle := s.Of(
		s.Font(l.ctx.th.Font),
		s.FontSize(l.ctx.th.FontSize*0.92),
		s.FontWeight(s.Weight(500)),
		s.LineHeight(1),
	)
	width := max(float32(22), ui.ShapeText(label, textStyle, 0).Width+8)
	rep.Text = ""
	rep.Width = width
	rep.AccessWidth = width
	rep.CaretAfter = true
	rep.ContentKey = fmt.Sprintf("fn:%s:%.2f", label, l.ctx.th.FontSize)
	rep.Content = func(el ui.Element, _ editor.Replacement) {
		el.Style(
			s.Width(width),
			s.Justify(s.Center),
			s.Align(s.Start),
		).Children(func() {
			ui.Text(label).Style(textStyle, s.TextColor(appPalette.TextMuted)).Unselectable()
		})
	}
	return rep
}

func supportedLiveHTML(raw string) bool {
	raw = strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(raw, "<details") || strings.HasPrefix(raw, "<table") ||
		strings.HasPrefix(raw, "<img") || strings.HasPrefix(raw, "<figure") ||
		strings.HasPrefix(raw, "<svg") || strings.HasPrefix(raw, "<!--")
}

func (l *liveReader) lineY(line int) float32 {
	return float32(l.st.LineTop(line) - l.st.ScrollY())
}

func (l *liveReader) lineBottom(line int) float32 {
	y := l.lineY(line + 1)
	if line+1 == l.st.Buffer.LineCount() {
		y -= readerBottomPadding
	}
	return y
}

func liveQuoteInset(th *markdown.Theme) float32 {
	return th.FontSize*1.35 + 6
}

func (l *liveReader) quoteRail(quote liveQuote) ui.Rect {
	top := l.lineY(quote.first) - liveQuoteRailExtend
	bottom := l.lineBottom(quote.last) + liveQuoteRailExtend
	x := l.st.TextX() - l.st.ScrollX() + float32(quote.depth-1)*liveQuoteInset(l.ctx.th)
	return ui.Rect{X: x, Y: top + liveQuoteRailOpticalOffset, W: l.ctx.th.QuoteBarWidth, H: bottom - top}
}

func (l *liveReader) drawQuoteRails(p *ui.Painter, bounds ui.Rect) {
	quotes := l.projection.quotes
	if len(quotes) == 0 {
		return
	}
	first, last := l.st.VisibleLines()
	start := sort.Search(len(quotes), func(i int) bool { return quotes[i].last >= first-1 })
	p.Clip(bounds, 0, func() {
		for _, quote := range quotes[start:] {
			if quote.first > last+1 || quote.last < first-1 {
				continue
			}
			rail := l.quoteRail(quote)
			rail.X += bounds.X
			rail.Y += bounds.Y
			color := l.ctx.th.QuoteBar
			if quote.alert != parser.NoAlert {
				color = l.ctx.th.Alerts[quote.alert-1]
			}
			p.Fill(rail, color, rail.W/2)
		}
	})
}

func (l *liveReader) input(ev editor.InputEvent) bool {
	deferEdit := l.canDeferPlainEdit(ev)
	command := l.st.InputCommand(ev)
	// 撤销或重做普通文本时直接刷新到最终版本，避免先排版即将被替换的版本
	history := (command == editor.Undo || command == editor.Redo) &&
		len(l.projection.blocks) == 0 && len(l.grid) == 0
	if l.deferVersion != 0 && !deferEdit && !history &&
		ev.Kind != editor.InputPointerMove && ev.Kind != editor.InputScroll && l.flushDeferred != nil {
		l.flushDeferred()
	}
	if editorInputMayMoveViewport(ev.Kind) {
		l.finishTableMotion()
		l.finishImageDeleteMotion()
	}
	l.deferVersion = 0
	previousDelete := l.tableDelete
	previousCodeDelete := l.emptyCodeDelete
	previousQuoteDelete := l.quoteDelete
	if ev.Kind != editor.InputPointerMove && ev.Kind != editor.InputScroll {
		l.tableDelete = liveTableDeletePress{}
		l.emptyCodeDelete = liveEmptyCodeDelete{}
		l.quoteDelete = liveQuoteDeletePress{}
	}
	if ev.Kind == editor.InputPointerDown {
		l.tableGoal = liveTableGoal{}
	}
	if l.tableScrollPointer(ev) {
		return true
	}
	// 右键打开快捷插入菜单时保留原有光标位置，不把光标挪到鼠标点击处
	if ev.Kind == editor.InputPointerDown && ev.Button == 1 && !l.st.ReadOnly {
		if _, hit := l.insertMenuTargetAt(ui.Point{X: ev.X, Y: ev.Y}); hit {
			return true
		}
	}
	if l.blockInsertInput(ev) {
		return true
	}
	if l.tableCellSelectInput(ev) {
		return true
	}
	if l.bottomDeleteInput(ev) {
		return true
	}
	if l.linkPointer(ev) {
		return true
	}
	if l.formatShortcut(ev) {
		return true
	}
	if l.collapseOutOfInlineFormat(ev) {
		return true
	}
	if l.pasteImage(ev) {
		return true
	}
	if l.pasteTable(ev) {
		return true
	}
	if l.imageInput(ev) {
		return true
	}
	if l.listIndent(ev) {
		return true
	}
	if l.keepCaretInEmptyQuote(ev) || l.quotePointer(ev) ||
		l.tableInput(ev, previousDelete) {
		return true
	}
	if l.deleteTrackedBlockSeparator(ev) {
		return true
	}
	if l.codeInput(ev, previousCodeDelete) {
		return true
	}
	if l.inlineCodeArrow(ev) {
		return true
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
		if l.quoteEnter() || l.createTableOnEnter() || l.plainEnterOnUnrenderedList() {
			return true
		}
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyDelete && ev.Mods == 0 {
		if l.deleteHeadingHash() || l.deleteEmptyQuote() || l.deleteQuoteAtCaret(ev, previousQuoteDelete) || l.deleteAcrossBlankSeparator() {
			return true
		}
		if l.deleteInlineSyntax(ev) || l.moveAcrossInlineMarker(ev) || l.protectMarkerBoundary(ev) {
			return true
		}
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyBackspace && ev.Mods == 0 {
		if l.backspaceAcrossBlankSeparator() || l.deleteEmptyQuote() || l.deleteHeadingHash() || l.deleteQuoteAtCaret(ev, previousQuoteDelete) ||
			l.deleteInlineSyntax(ev) || l.moveAcrossInlineMarker(ev) || l.protectMarkerBoundary(ev) {
			return true
		}
	}
	if ev.Kind == editor.InputCommand || ev.Kind == editor.InputKeyDown && ev.Mods != 0 {
		if l.deleteInlineSyntax(ev) {
			return true
		}
	}
	if ev.Kind == editor.InputText && strings.TrimSpace(ev.Text) != "" ||
		command == editor.Paste && strings.TrimSpace(ui.Current().Clipboard().Text()) != "" {
		sel := l.st.Selection()
		l.keepBlocksAroundBlankLine(sel.Anchor, sel.Head)
	}
	if l.orderedListInput(ev, command) {
		return true
	}
	if deferEdit {
		l.deferVersion = l.st.Buffer.Version() + 1
	}
	if ev.Kind == editor.InputKeyDown && ev.Mods&^ui.Shift == 0 && (ev.Key == ui.KeyUp || ev.Key == ui.KeyDown) {
		return l.moveThroughBlock(ev)
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 && !l.st.ReadOnly {
		if sel := l.st.Selection(); sel.Anchor == sel.Head && len(l.st.Selections()) == 1 {
			snap := l.st.Buffer.Snapshot()
			l.markPreserveBlank(snap, snap.LineOf(sel.Head))
		}
	}
	return false
}

func (l *liveReader) markPreserveBlank(snap editor.Snapshot, line int) {
	if !l.preserveBlank || l.preserveBlankVersion == snap.Version() {
		l.preserveBlank = true
		l.preserveBlankFrom = line
		l.preserveBlankVersion = snap.Version()
	} else {
		l.preserveBlankFrom = min(l.preserveBlankFrom, line)
	}
}

func (l *liveReader) headingNavigation(line int) editor.LineNavigation {
	headings := l.projection.headings
	i := sort.Search(len(headings), func(i int) bool { return headings[i].line >= line })
	if i < len(headings) && headings[i].line == line {
		return editor.LineNavigation{Group: headings[i].level, TextStart: headings[i].textStart}
	}
	return editor.LineNavigation{}
}

func (l *liveReader) keepCaretInEmptyQuote(ev editor.InputEvent) bool {
	switch ev.Kind {
	case editor.InputPointerDown:
	case editor.InputKeyDown:
		switch ev.Key {
		case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
		default:
			return false
		}
	default:
		return false
	}
	if l.st.ReadOnly || len(l.projection.quotes) == 0 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	quote, ok := l.projection.quoteAt(line)
	if !ok || quote.first != quote.last {
		return false
	}
	_, content, marked := quoteLineContent(snap.Line(line))
	return marked && strings.TrimSpace(content) == "" && len(l.st.Selections()) == 1
}

func (l *liveReader) hasListMarkerOnLine(snap editor.Snapshot, line int) bool {
	for _, mark := range l.projection.markers {
		if mark.isList() && snap.LineOf(mark.Start) == line {
			return true
		}
	}
	return false
}

// plainEnterOnUnrenderedList prevents Markdown list auto-continuation on
// indented list markers that were not rendered as lists.
func (l *liveReader) plainEnterOnUnrenderedList() bool {
	if !l.ready || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || l.inCode(sel.Head) {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	info, ok := parseListMarkerLine(snap, line)
	if !ok || info.indentBytes == 0 || sel.Head < info.markerEnd || l.hasListMarkerOnLine(snap, line) {
		return false
	}
	l.markPreserveBlank(snap, line)
	if _, quoted := l.projection.quoteAt(line); quoted {
		if prefix, _, ok := quoteLineContent(snap.Line(line)); ok {
			l.st.Insert("\n" + strings.TrimRight(prefix, " \t") + " ")
			return true
		}
	}
	l.st.Insert("\n")
	return true
}

func (l *liveReader) quoteEnter() bool {
	if l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head || l.inCode(sel.Head) {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	quote, ok := l.projection.quoteAt(line)
	prefix, content, marked := quoteLineContent(snap.Line(line))
	if !ok {
		if !marked || prefix[len(prefix)-1] != '>' {
			return false
		}
		indent := min(len(prefix)-1, sel.Head-snap.LineStart(line))
		l.st.Insert("\n" + prefix[:indent])
		return true
	}
	if marked {
		if strings.TrimSpace(content) != "" {
			return false
		}
		if quote.first == quote.last {
			return l.clearQuoteLine(snap, line)
		}
		if line == quote.first {
			return false
		}
		// Keep a blank separator so subsequent typing cannot continue the quote.
		start := snap.LineStart(line)
		if l.st.ReplaceRange(start, snap.LineEnd(line), "\n", start+1) {
			l.quoteExitLine = line
			l.quoteExitVersion = l.st.Buffer.Version()
			return true
		}
		return false
	}
	for prev := line - 1; prev >= quote.first; prev-- {
		if prefix, _, ok = quoteLineContent(snap.Line(prev)); ok {
			l.markPreserveBlank(snap, line)
			l.st.Insert("\n" + strings.TrimRight(prefix, " \t") + " ")
			return true
		}
	}
	return false
}

// mapEditedOffset shifts a byte offset across a single range replacement.
func mapEditedOffset(at, start, end, newLen int) int {
	switch {
	case at <= start:
		return at
	case at >= end:
		return at + newLen - (end - start)
	default:
		return start + newLen
	}
}

// blockSeparatorInputPrefix keeps a blank separator when typing after a quote, table, or HTML block.
func (l *liveReader) blockSeparatorInputPrefix(at int) string {
	if !l.ready {
		return ""
	}
	snap := l.st.Buffer.Snapshot()
	if snap.Version() != l.version {
		return ""
	}
	line := snap.LineOf(at)
	if line == 0 || strings.TrimSpace(snap.Line(line)) != "" {
		return ""
	}
	if l.tableEndsAt(line - 1) {
		return "\n"
	}
	lines := l.projection.quoteLines
	if len(lines) > 0 {
		i := sort.SearchInts(lines, line)
		if i > 0 && lines[i-1] == line-1 && (i == len(lines) || lines[i] != line) {
			return "\n"
		}
	}
	blocks := l.projection.blocks
	if len(blocks) > 0 {
		prevEnd := snap.LineEnd(line - 1)
		i := sort.Search(len(blocks), func(i int) bool { return blocks[i].end >= prevEnd })
		if i < len(blocks) && blocks[i].kind == parser.HTMLBlock && len(blocks[i].images.Items) == 0 && snap.LineOf(blocks[i].end) == line-1 {
			return "\n"
		}
	}
	return ""
}

func (l *liveReader) isBlankSeparator(line int) bool {
	i := sort.SearchInts(l.blankSeparators, line)
	return i < len(l.blankSeparators) && l.blankSeparators[i] == line
}

func (l *liveReader) isSeparatorBlockLine(snap editor.Snapshot, line int) bool {
	if l.tableRowAt(line) >= 0 || l.renderedBlockEndsAt(snap, line) || l.imageStartsAt(snap, line) {
		return true
	}
	if _, ok := l.codeAtLine(line); ok {
		return true
	}
	start := snap.LineStart(line)
	return l.inCode(start) || l.opaqueBlockAt(snap, start)
}

func (l *liveReader) leadingInlineStart(at, lineStart int) int {
	markers := l.projection.markers
	lo := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= lineStart })
	for at > lineStart {
		moved := false
		for i := lo; i < len(markers) && markers[i].Start < at; i++ {
			mark := markers[i]
			if mark.has(markerInline) && !mark.has(markerImage) && mark.End == at {
				at = mark.Start
				moved = true
				break
			}
		}
		if !moved {
			break
		}
	}
	return at
}

func (l *liveReader) trailingInlineEnd(at, lineEnd int) int {
	markers := l.projection.markers
	for at < lineEnd {
		moved := false
		i := sort.Search(len(markers), func(i int) bool { return markers[i].Start >= at })
		for ; i < len(markers) && markers[i].Start == at; i++ {
			mark := markers[i]
			if mark.has(markerInline) && !mark.has(markerImage) && mark.End <= lineEnd {
				at = mark.End
				moved = true
				break
			}
		}
		if !moved {
			break
		}
	}
	return at
}

func (l *liveReader) backspaceAcrossBlankSeparator() bool {
	if l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	if line < 2 {
		return false
	}
	lineStart, lineEnd := snap.LineStart(line), snap.LineEnd(line)
	if l.leadingInlineStart(sel.Head, lineStart) != lineStart {
		return false
	}
	if sel.Head == lineEnd {
		if snap.Line(line-1) != "" {
			return false
		}
		if quote, ok := l.projection.quoteAt(line - 2); ok && quote.last == line-2 {
			// Remove both newlines around the separator inserted when leaving a quote.
			at := snap.LineEnd(quote.last)
			return l.st.ReplaceRange(at, sel.Head, "", at)
		}
		if !l.isBlankSeparator(line-1) || strings.TrimSpace(snap.Line(line-2)) == "" {
			return false
		}
		if l.tableRowAt(line-2) >= 0 || l.inCode(snap.LineStart(line-2)) || l.renderedBlockEndsAt(snap, line-2) {
			return false
		}
		at := snap.LineEnd(line - 2)
		if line+1 < snap.LineCount() && snap.Line(line+1) == "" {
			return l.st.ReplaceRange(at, sel.Head, "", at)
		}
		if line+1 < snap.LineCount() && (l.tableRowAt(line+1) >= 0 || l.imageStartsAt(snap, line+1) || l.opaqueBlockAt(snap, snap.LineStart(line+1))) {
			return false
		}
		// Preserve the remaining Markdown separator while moving the caret onto the line above.
		return l.st.ReplaceRange(sel.Head-1, sel.Head, "", at)
	}
	if strings.TrimSpace(snap.Line(line-1)) != "" || !l.isBlankSeparator(line-1) || strings.TrimSpace(snap.Line(line-2)) == "" {
		return false
	}
	if l.isSeparatorBlockLine(snap, line-2) || l.isSeparatorBlockLine(snap, line) {
		return false
	}
	at := snap.LineEnd(line - 2)
	return l.st.ReplaceRange(at, lineStart, "", at)
}

func (l *liveReader) deleteAcrossBlankSeparator() bool {
	if l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	if line+2 >= snap.LineCount() {
		return false
	}
	lineEnd := snap.LineEnd(line)
	if l.trailingInlineEnd(sel.Head, lineEnd) != lineEnd {
		return false
	}
	if strings.TrimSpace(snap.Line(line)) == "" || strings.TrimSpace(snap.Line(line+1)) != "" ||
		!l.isBlankSeparator(line+1) || strings.TrimSpace(snap.Line(line+2)) == "" {
		return false
	}
	if l.isSeparatorBlockLine(snap, line) || l.isSeparatorBlockLine(snap, line+2) {
		return false
	}
	return l.st.ReplaceRange(lineEnd, snap.LineStart(line+2), "", lineEnd)
}

func (l *liveReader) clearQuoteLine(snap editor.Snapshot, line int) bool {
	at := snap.LineStart(line)
	return l.st.ReplaceRange(at, snap.LineEnd(line), "", at)
}

func (l *liveReader) deleteEmptyQuote() bool {
	if l.st.ReadOnly || len(l.projection.quotes) == 0 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	quote, ok := l.projection.quoteAt(line)
	if !ok {
		return false
	}
	_, content, marked := quoteLineContent(snap.Line(line))
	if !marked || strings.TrimSpace(content) != "" || len(l.st.Selections()) != 1 {
		return false
	}
	if quote.first == quote.last {
		return l.clearQuoteLine(snap, line)
	}
	allEmpty := true
	for current := quote.first; current <= quote.last; current++ {
		if _, text, marked := quoteLineContent(snap.Line(current)); !marked || strings.TrimSpace(text) != "" {
			allEmpty = false
			break
		}
	}
	if allEmpty {
		start := snap.LineStart(quote.first)
		return l.st.ReplaceRange(start, snap.LineStart(quote.last+1), "", start)
	}
	if line == quote.first {
		return l.clearQuoteLine(snap, line)
	}
	// 引用内的空续行整行移除，避免在已有段间空行前再留一行
	at := snap.LineEnd(line - 1)
	return l.st.ReplaceRange(at, snap.LineEnd(line), "", at)
}

func quoteLinePrefix(line string) (prefix string, depth int, content string, ok bool) {
	return quoteLinePrefixLimit(line, 0)
}

// quoteLinePrefixLimit parses up to maxDepth blockquote '>' prefixes (0 = unlimited).
// After the first '>', arbitrary list indentation spaces before a nested '>' are allowed.
func quoteLinePrefixLimit(line string, maxDepth int) (prefix string, depth int, content string, ok bool) {
	at := 0
	for maxDepth <= 0 || depth < maxDepth {
		start := at
		maxSpaces := 3
		if depth > 0 {
			maxSpaces = len(line)
		}
		for at < len(line) && at-start < maxSpaces && (line[at] == ' ' || line[at] == '\t') {
			at++
		}
		if at >= len(line) || line[at] != '>' {
			at = start
			break
		}
		at++
		if at < len(line) && (line[at] == ' ' || line[at] == '\t') {
			at++
		}
		depth++
	}
	if depth == 0 {
		return "", 0, "", false
	}
	return line[:at], depth, line[at:], true
}

func nestedQuoteLineContent(line string) (start, content string, ok bool) {
	prefix, _, content, ok := quoteLinePrefixLimit(line, 0)
	return prefix, content, ok
}

func quoteLineContent(line string) (start, content string, ok bool) {
	prefix, _, content, ok := quoteLinePrefix(line)
	return prefix, content, ok
}

func (l *liveReader) deleteEmptyCodeBlock() bool {
	if !l.ready || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	code, ok := l.codeAtLine(snap.LineOf(sel.Head))
	if !ok || !l.isEmptyFencedCode(snap, code) {
		return false
	}
	l.deleteBlockLines(snap, code.lines.first, code.lines.last+1, nil)
	return true
}

func openingCodeFence(line string) (byte, int, bool) {
	line = strings.TrimSpace(line)
	if len(line) < 3 || line[0] != '`' && line[0] != '~' {
		return 0, 0, false
	}
	ch := line[0]
	i := 0
	for i < len(line) && line[i] == ch {
		i++
	}
	return ch, i, i >= 3
}

func codeFence(line string, ch byte, fence int, closing bool) bool {
	line = strings.TrimSpace(line)
	i := 0
	for i < len(line) && line[i] == ch {
		i++
	}
	return i >= fence && (!closing || i == len(line))
}

func (l *liveReader) materializeMissingTableCell(row liveGridRow, col int) bool {
	if l.st.ReadOnly || col < 0 || col >= row.columns {
		return false
	}
	backed := 0
	for _, cell := range row.cells {
		if cell.displayEnd > cell.start {
			backed++
		}
	}
	if col < backed {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	if row.line < 0 || row.line >= snap.LineCount() {
		return false
	}
	line := snap.Line(row.line)
	trimmed := strings.TrimRight(line, " \t")
	missing := col - backed + 1
	insertAt := snap.LineStart(row.line) + len(trimmed)
	var text string
	var caret int
	if hasUnescapedTrailingPipe(trimmed) {
		text = strings.Repeat(" |", missing)
		caret = insertAt + 2*(missing-1)
	} else {
		text = " |" + strings.Repeat(" |", missing)
		caret = insertAt + 2*missing
	}
	l.st.ReplaceRange(insertAt, snap.LineEnd(row.line), text, caret)
	return true
}

func hasUnescapedTrailingPipe(line string) bool {
	if len(line) == 0 || line[len(line)-1] != '|' {
		return false
	}
	slashes := 0
	for i := len(line) - 2; i >= 0 && line[i] == '\\'; i-- {
		slashes++
	}
	return slashes%2 == 0
}

func (l *liveReader) hasTableImage() bool {
	for _, row := range l.grid {
		for _, cell := range row.cells {
			for _, pc := range cell.pieces {
				if pc.image != nil {
					return true
				}
			}
		}
	}
	return false
}

func (l *liveReader) imageStartsAt(snap editor.Snapshot, line int) bool {
	blocks := l.projection.blocks
	start := snap.LineStart(line)
	index := sort.Search(len(blocks), func(index int) bool { return blocks[index].start >= start })
	return index < len(blocks) && len(blocks[index].images.Items) > 0 && snap.LineOf(blocks[index].start) == line
}

// canDeferPlainEdit keeps the mapped decorations during consecutive prose edits.
func (l *liveReader) canDeferPlainEdit(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputText && !(ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyBackspace && ev.Mods == 0) {
		return false
	}
	if ev.Kind == editor.InputText && (l.typingFormat != liveFormatNone ||
		l.typingFormatExit != 0 && l.typingFormatExit == l.st.Cursor()+1) {
		return false
	}
	if !l.ready || l.cell.end != 0 || l.blockLine >= 0 || len(l.projection.strikes) > 0 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	trimmed := strings.TrimSpace(snap.Line(line))
	if line != l.line || trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	text := ev.Text
	if ev.Kind == editor.InputKeyDown {
		start := snap.LineStart(line)
		if sel.Head <= start {
			return false
		}
		at := max(start, sel.Head-utf8.UTFMax)
		r, size := utf8.DecodeLastRuneInString(snap.Slice(at, sel.Head))
		if sel.Head-size == start && sel.Head == snap.LineEnd(line) {
			return false
		}
		text = string(r)
	}
	if text == "" {
		return false
	}
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

// moveThroughBlock reaches source rows hidden behind a rendered block.
func (l *liveReader) moveThroughBlock(ev editor.InputEvent) bool {
	sel := l.st.Selection()
	snap := l.st.Buffer.Snapshot()
	pos := snap.Pos(sel.Head)
	direction := 1
	if ev.Key == ui.KeyUp {
		direction = -1
	}
	next := pos.Line + direction
	if next < 0 || next >= snap.LineCount() {
		return false
	}
	for _, block := range l.projection.blocks {
		if first, last := snap.LineOf(block.start), snap.LineOf(block.end); next >= first && next <= last {
			if _, editable := l.codeAtLine(first); block.kind == parser.CodeBlock && editable {
				return false
			}
			at := snap.Offset(editor.Pos{Line: next, Col: pos.Col})
			if ev.Mods == 0 && sel.Anchor == sel.Head {
				for _, item := range block.images.Items {
					if item.End <= item.Start || next < snap.LineOf(item.Start) || next > snap.LineOf(item.End) {
						continue
					}
					at = item.End
					if direction > 0 {
						break
					}
				}
			}
			if ev.Mods&ui.Shift != 0 {
				l.st.Select(sel.Anchor, at)
			} else {
				l.st.Select(at, at)
			}
			return true
		}
	}
	return false
}

func (l *liveReader) mount(c *ui.Context, editorEl ui.Element, readerWidth func() float32, immersive *ui.Animated, scroll *ui.Signal[float32]) func() {
	cleaned := false
	l.focusEditor = func() { editorEl.Focus(ui.FocusOptions{PreventScroll: true}) }
	l.ctx.onMediaLoad = func() {
		if cleaned {
			return
		}
		if l.hasTableImage() {
			l.mediaLoadGen++
			l.ready = false
			l.update(c, l.st.Buffer.Snapshot(), l.st.Selection().Head)
		}
		l.st.Refresh()
	}
	l.mountTableMotion(editorEl)
	l.mountImageMotion(editorEl)
	size := editorEl.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(width, prev float32) {
		if cleaned || width <= 0 || width == prev {
			return
		}
		sel := l.st.Selection()
		l.update(c, l.st.Buffer.Snapshot(), sel.Head)
	})

	original := l.st.Theme
	var textCursor editor.CursorShape
	cursorHidden := false
	theme := *original
	theme.Tokens[editor.TokenHeading].Color = l.ctx.th.Strong
	theme.Tokens[editor.TokenCode].Color = l.ctx.th.Code
	theme.Tokens[editor.TokenDeleted].Color = l.ctx.th.Muted
	l.st.Theme = &theme
	l.st.CursorTextHeight = true
	l.st.Refresh()
	type selectionState struct {
		version uint64
		focused bool
		editor.Selection
		blockInsertGen    uint64
		blockSelectionGen uint64
		imageDeleteGen    uint64
	}
	blockInsertGen := ui.NewSignal(uint64(0))
	l.blockInsertGen = blockInsertGen
	blockSelectionGen := ui.NewSignal(uint64(0))
	l.blockSelectionGen = blockSelectionGen
	imageDeleteGen := ui.NewSignal(uint64(0))
	l.imageDeleteGen = imageDeleteGen
	selection := ui.NewSignal(editor.Selection{})
	ready := ui.NewSignal(false)
	drag := ui.NewSignal(uint64(0))
	l.dragSignal = drag
	ui.Watch(drag.Get, func(_, _ uint64) {
		if cleaned {
			return
		}
		editorEl.Repaint()
	})
	if scroll != nil {
		ui.Watch(scroll.Get, func(_, _ float32) {
			if cleaned || !l.projection.windowed {
				return
			}
			snap := l.st.Buffer.Snapshot()
			visFirst, visLast := l.st.VisibleLines()
			if !l.projection.windowCovers(visFirst, visLast, l.line, snap.LineCount()) {
				l.update(c, snap, l.st.Selection().Head)
			}
		})
	}
	var cancel func()
	var refresh func()
	var cancelDocRelease func()
	scheduleDocRelease := func() {
		if cancelDocRelease != nil {
			cancelDocRelease()
			cancelDocRelease = nil
		}
		cancelDocRelease = c.After(1500*time.Millisecond, func() {
			cancelDocRelease = nil
			if !cleaned {
				l.projection.releaseDoc()
				l.releaseIdleScratch()
			}
		})
	}
	l.flushDeferred = func() {
		if cleaned {
			return
		}
		if refresh != nil {
			refresh()
			refresh = nil
		}
		l.deferVersion = 0
		l.update(c, l.st.Buffer.Snapshot(), l.st.Selection().Head)
	}
	ui.Watch(func() selectionState {
		return selectionState{l.st.Version(), l.st.Focused(), l.st.Selection(), blockInsertGen.Get(), blockSelectionGen.Get(), imageDeleteGen.Get()}
	}, func(now, prev selectionState) {
		if cleaned {
			return
		}
		snap := l.st.Buffer.Snapshot()
		l.settleBlockInsert(snap, now.Head)
		if refresh != nil {
			refresh()
			refresh = nil
		}
		if now.version == l.deferVersion && now.version != prev.version && snap.LineOf(now.Head) == l.line {
			refresh = c.After(90*time.Millisecond, func() {
				sel := l.st.Selection()
				l.update(c, l.st.Buffer.Snapshot(), sel.Head)
			})
		} else {
			l.update(c, snap, now.Head)
		}
		if now.version != prev.version {
			scheduleDocRelease()
		}
		if now.Head != prev.Head {
			l.revealTableCaret(snap.LineOf(now.Head), now.Head)
		}
		selectingImage := false
		_, selectedBlock := l.activeBlockSelection(snap)
		_, _, selectedTableCells := l.activeTableCellSelection(snap)
		onOpaqueBlock := selectedBlock || selectedTableCells
		if l.version == snap.Version() && now.Anchor == now.Head && !l.blockInsert.active && len(l.projection.blocks) > 0 {
			if at, image := l.imageSelectionOffset(snap, now.Head); image && len(l.st.Selections()) == 1 {
				selectingImage = true
				if at != now.Head {
					scroll := l.st.ScrollY()
					l.st.Select(at, at)
					l.st.SetScrollY(scroll)
					now.Selection = editor.Selection{Anchor: at, Head: at}
				}
			} else if len(l.st.Selections()) == 1 && l.opaqueBlockAt(snap, now.Head) {
				onOpaqueBlock = true
			}
		}
		hideCursor := selectingImage || onOpaqueBlock || l.blockInsert.active || l.imageDeleteActive()
		if hideCursor != cursorHidden {
			cursorHidden = hideCursor
			if cursorHidden {
				textCursor = l.st.CursorShape
				l.st.CursorShape = editor.CursorNone
			} else {
				l.st.CursorShape = textCursor
			}
			l.st.Refresh()
		}
		selection.Set(now.Selection)
		wasReady := ready.Peek()
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if now.focused && now.Head != now.Anchor && !l.st.FindOpen() {
			if !wasReady {
				ready.Set(false)
				cancel = c.After(120*time.Millisecond, func() { ready.Set(l.st.Focused() && !l.st.FindOpen()) })
			}
		} else {
			ready.Set(false)
		}
	})
	cleanup := func() {
		if cleaned {
			return
		}
		cleaned = true
		l.focusEditor = nil
		l.ctx.onMediaLoad = l.st.Refresh
		l.dragSignal = nil
		if refresh != nil {
			refresh()
		}
		if cancel != nil {
			cancel()
		}
		if cancelDocRelease != nil {
			cancelDocRelease()
		}
		l.st.Theme = original
		if cursorHidden {
			l.st.CursorShape = textCursor
		}
		l.blockInsertGen = nil
		l.blockSelectionGen = nil
		l.imageDeleteGen = nil
		l.detach()
	}
	ui.OnCleanup(cleanup)
	ui.Show(func() bool { return ready.Get() }, func() {
		anchor := func() ui.Rect {
			sel := selection.Get()
			scroll.Get()
			r, _ := l.st.Rect(min(sel.Head, sel.Anchor))
			return r
		}
		ui.Row().Style(
			s.Position(s.Absolute), s.ZIndex(2), s.Height(selectionToolbarHeight),
			s.Padding(selectionToolbarPadding), s.Gap(selectionToolbarGap), s.Align(s.Center),
			s.Left(func() float32 {
				return min(max(4, anchor().X+editorHorizontalPadding), max(4, readerWidth()-selectionToolbarWidth-4))
			}),
			s.Top(func() float32 {
				a := anchor()
				top := readerTopPaddingFor(immersive.Get(), c.Size().Get().Height) + a.Y
				if top < 38 {
					return max(2, top+a.H+5)
				}
				return top - selectionToolbarHeight - 4
			}),
			s.Background(selectionToolbarBackground), s.Radius(10),
			s.BorderWidth(1), s.BorderStyle(s.Solid), s.BorderColor(selectionToolbarBorder),
			popoverElevation(),
			selectionToolbarEnterMotion,
		).KeepFocus().Children(func() {
			tools := []struct {
				title string
				kind  liveFormatKind
				icon  *ui.SVG
			}{
				{"加粗", liveFormatBold, icons.FormatBold},
				{"斜体", liveFormatItalic, icons.FormatItalic},
				{"行内代码", liveFormatCode, icons.FormatCode},
				{"删除线", liveFormatStrike, icons.FormatStrike},
			}
			for _, tool := range tools {
				tool := tool
				active := func() bool {
					sel := selection.Get()
					return l.formatActive(tool.kind, min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head))
				}
				hovered := ui.NewSignal(false)
				pressed := ui.NewSignal(false)
				ui.ButtonBase().Label(l10n.T(tool.title)).KeepFocus().Style(
					s.Width(selectionToolbarButtonSize), s.Height(selectionToolbarButtonSize),
					s.Padding(0), s.Gap(0), s.Radius(6),
					s.Background(func() s.Color {
						switch {
						case active() && pressed.Get():
							return selectionToolbarActivePressed
						case active() && hovered.Get():
							return selectionToolbarActiveHover
						case active():
							return selectionToolbarActiveBackground
						case pressed.Get():
							return selectionToolbarPressedBackground
						case hovered.Get():
							return selectionToolbarHoverBackground
						}
						return s.Transparent
					}),
					s.BorderWidth(0),
					s.TextColor(selectionToolbarIcon),
					s.Checked(s.TextColor(selectionToolbarActiveIcon)),
				).Checked(active).OnHover(hovered.Set).OnPress(pressed.Set).Children(func() {
					ui.Icon(tool.icon).Style(s.Width(selectionToolbarIconSize), s.Height(selectionToolbarIconSize))
				}).OnClick(func() {
					l.toggleFormat(tool.kind)
				})
			}
		})
	})
	return cleanup
}

func (l *liveReader) drawStrikes(p *ui.Painter, bounds ui.Rect) {
	if len(l.projection.strikes) == 0 {
		return
	}
	snap := l.st.Buffer.Snapshot()
	if snap.Version() != l.version {
		return
	}
	first, last := l.st.VisibleLines()
	lo, hi := snap.LineStart(first), snap.LineEnd(last)
	p.Clip(bounds, 0, func() {
		for _, strike := range l.projection.strikes {
			start, end := max(lo, strike.start), min(hi, strike.end)
			if start < end {
				color := l.textColor(snap.LineOf(start), l.ctx.th.Text)
				drawEditorRangeRule(p, l.st, bounds, start, snap.Slice(start, end), 0, end-start, color, .52, 0)
			}
		}
	})
}
