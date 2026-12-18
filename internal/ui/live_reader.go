package ui

import (
	"path/filepath"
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

	"github.com/ywxzm03/Miora/internal/app"
	"github.com/ywxzm03/Miora/internal/l10n"
	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
	"github.com/ywxzm03/Miora/internal/markdownview"
	"github.com/ywxzm03/Miora/internal/settings"
)

const (
	liveBlankLineHeight float32 = 0.55
	liveQuoteGapHeight  float32 = 0.42
	// 压到实际渲染为 0 的极小行高，避免块前输入或删除文字时推动块
	liveCollapsedLineHeight    float32 = 0.001
	liveQuoteRailExtend        float32 = 2
	liveQuoteRailOpticalOffset float32 = 1.5
	liveBlockDragSlop          float32 = 3
)

type liveReader struct {
	st                   *editor.State
	projection           liveProjection
	ctx                  *previewRenderCtx
	version              uint64
	ready                bool
	line                 int
	cell                 liveRange
	grid                 []liveGridRow
	codes                []liveCode
	tableWidth           float32
	tableScrollDrag      liveTableScrollDrag
	tableGoal            liveTableGoal
	tableMotion          *liveTableMotion
	imageMotion          *liveImageMotion
	imageDeleteGen       *ui.Signal[uint64]
	blockInsert          liveBlockInsert
	blockInsertGen       *ui.Signal[uint64]
	blockSeparators      []liveBlockSeparator
	blockSeparatorSource string
	tableDelete          liveTableDeletePress
	emptyCodeDelete      liveEmptyCodeDelete
	blockSelection       liveBlockSelection
	blockSelectionGen    *ui.Signal[uint64]
	blockDeleteLanding   liveBlockDeleteLanding
	editingImage         liveEditingImage
	autoEditMath         liveAutoEditMath
	blockLine            int
	replacements         []editor.Replacement
	blocks               []editor.Block
	blankSeparators      []int
	preserveBlank        bool
	preserveBlankFrom    int
	preserveBlankVersion uint64
	deferVersion         uint64
	flushDeferred        func()
	drag                 liveBlockDrag
	dragSignal           *ui.Signal[uint64]
	changeCodeLanguage   func(int, string) bool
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

func newLiveReader(tab *app.Tab, vb *viewBridge, openLink func(string), changeLanguage func(int, string) bool) *liveReader {
	var dir string
	if tab.Path != "" {
		dir = filepath.Dir(tab.Path)
	}
	l := &liveReader{
		st:         tab.Editor,
		projection: liveProjection{doc: parser.New(mdxmd.PreviewExtensions)},
		ctx:        &previewRenderCtx{th: markdownTheme(), images: vb.images, math: vb.math, mermaid: vb.mermaid, baseDir: dir, onLink: openLink},
	}
	l.changeCodeLanguage = changeLanguage
	l.ctx.onChangeLang = changeLanguage
	l.ctx.onMediaLoad = l.st.Refresh
	l.st.OnDefinition = l.followLink
	return l
}

func (l *liveReader) applyTypography(c *ui.Context, gen settings.GeneralConfig) {
	gen = gen.Normalized()
	l.ctx.th.Font = gen.FontFamily
	l.ctx.th.FontSize = float32(gen.FontSize)
	l.ctx.th.LineHeight = gen.LineHeight
	l.ready = false
	l.update(c, l.st.Buffer.Snapshot(), l.st.Selection().Head)
	l.st.Refresh()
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
		return false
	}
	head := sel.Head
	snap := l.st.Buffer.Snapshot()
	if snap.Version() != l.version {
		l.projection.read(snap, l.ctx.th)
	}
	caretLine := snap.LineOf(head)
	for _, mark := range l.projection.markers {
		if !mark.CaretAfter || (!mark.ordered && !mark.unordered && mark.task == parser.NoTask) {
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
		if indent {
			if mark.synthetic && !mark.canIndent {
				return true
			}
			if !mark.synthetic && !listCanIndent(l.projection.doc, snap, mark.block) {
				return true
			}
			edits := []editor.Edit{{Start: content, End: content, Text: "\t"}}
			end := max(head, mark.End) + 1
			// A new nested ordered list must start at 1, or its number
			// cannot interrupt the item above it and stays text.
			if mark.ordered && (mark.synthetic || listStartsNewNested(l.projection.doc, snap, mark.block)) {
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
			l.st.Buffer.Edit(edits...)
			l.st.Select(end, end)
			return true
		}
		removeLen := listUnindentBytes(l.projection.doc, snap, mark, content)
		if removeLen > 0 {
			edits := []editor.Edit{{Start: content, End: content + removeLen}}
			end := max(content, head-removeLen)
			if mark.ordered {
				num := mark.unindentNum
				if !mark.synthetic {
					num = listUnindentNumber(l.projection.doc, mark.block)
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
			l.st.Buffer.Edit(edits...)
			l.st.Select(end, end)
			return true
		}
		return shiftUnindent
	}
	return false
}

func listUnindentBytes(d *parser.Document, snap editor.Snapshot, mark liveMarker, content int) int {
	if content >= mark.Start || content >= snap.Len() {
		return 0
	}
	if snap.Slice(content, content+1) == "\t" {
		return 1
	}
	if mark.depth <= 0 {
		return 0
	}
	// Space-indented nested list: remove the indentation added beyond the parent list item.
	parentIndent := 0
	if mark.synthetic {
		parentIndent = mark.parentIndent
	} else if mark.block > 0 {
		if list := d.Block(d.Block(mark.block).Parent); list.Parent > 0 {
			if parentItem := d.Block(list.Parent); parentItem.Kind == parser.Item {
				pLine := snap.LineOf(parentItem.Start)
				pContent := snap.LineStart(pLine)
				if prefix, _, quoted := nestedQuoteLineContent(snap.Line(pLine)); quoted {
					pContent += len(prefix)
				}
				parentIndent = max(0, parentItem.Start-pContent)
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
				mark.Text == "" && mark.Content == nil && mark.Editable == nil {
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
	l.st.Buffer.Edit(editor.Edit{Start: start, End: prefixEnd})
	next := visible - (prefixEnd - start)
	l.st.Select(next, next)
	return true
}

func (l *liveReader) quoteMarkerAtCaret() bool {
	if !l.ready || len(l.projection.quotes) == 0 || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	start, _, ok := quoteLineContent(snap.Line(line))
	return ok && sel.Head == snap.LineStart(line)+len(start)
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
	for _, mark := range l.projection.markers {
		if !mark.inline {
			continue
		}
		if mark.image {
			if ev.Key == ui.KeyDelete && mark.Start <= sel.Head && sel.Head < mark.End ||
				ev.Key == ui.KeyBackspace && mark.Start < sel.Head && sel.Head <= mark.End {
				l.st.Select(mark.Start, mark.End)
				l.st.Run(editor.Delete)
				return true
			}
			continue
		}
		switch {
		case ev.Key == ui.KeyDelete && mark.Start == sel.Head:
			l.st.Select(mark.End, mark.End)
			l.st.Run(editor.Delete)
			return true
		case ev.Key == ui.KeyBackspace && mark.End == sel.Head:
			l.st.Select(mark.Start, mark.Start)
			l.st.Run(editor.Backspace)
			return true
		}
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
	l.syncProjection()
	fullStart, fullEnd := l.expandInlineDeletion(start, end)
	if fullStart == start && fullEnd == end {
		return false
	}
	l.st.Select(fullStart, fullEnd)
	return l.st.Run(cmd)
}

func (l *liveReader) syncProjection() {
	if snap := l.st.Buffer.Snapshot(); snap.Version() != l.version {
		l.projection.read(snap, l.ctx.th)
	}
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
	for _, mark := range l.projection.markers {
		if mark.CaretAfter {
			continue
		}
		if ev.Key == ui.KeyDelete && mark.Start == sel.Head ||
			ev.Key == ui.KeyBackspace && mark.End == sel.Head {
			return true
		}
	}
	return false
}

func liveBottomPadding(last int) editor.Block {
	return editor.Block{
		Line:   last,
		Height: readerBottomPadding,
		Content: func(el ui.Element, _ editor.Block) {
			el.Style(s.Height(readerBottomPadding))
		},
	}
}

func (l *liveReader) detach() {
	l.st.SetReplacements(nil)
	l.st.SetLineStyles(nil)
	l.st.SetBlocks([]editor.Block{liveBottomPadding(l.st.Buffer.LineCount() - 1)})
	l.st.TextBackgrounds = nil
	l.st.CursorTextHeight = false
	l.st.Refresh()
	l.ready = false
	l.projection = liveProjection{doc: parser.New(mdxmd.PreviewExtensions)}
	l.grid, l.blocks, l.replacements = nil, nil, nil
	l.blankSeparators = nil
	l.preserveBlank = false
	l.codes = nil
	l.tableWidth = 0
	l.tableScrollDrag = liveTableScrollDrag{}
	l.tableGoal = liveTableGoal{}
	l.blockInsert = liveBlockInsert{}
	l.blockSeparators = nil
	l.blockSeparatorSource = ""
	l.tableDelete = liveTableDeletePress{}
	l.emptyCodeDelete = liveEmptyCodeDelete{}
	l.blockSelection = liveBlockSelection{}
	l.blockDeleteLanding = liveBlockDeleteLanding{}
	l.editingImage = liveEditingImage{}
	l.autoEditMath = liveAutoEditMath{}
	l.drag = liveBlockDrag{}
	l.dragSignal = nil
	l.flushDeferred = nil
	l.ctx.refDefs = ""
}

func (l *liveReader) update(c *ui.Context, snap editor.Snapshot, head int) {
	l.settleBlockInsert(snap, head)
	changed := !l.ready || snap.Version() != l.version
	if changed {
		l.reconcileBlockSeparators(snap.String())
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
	if changed {
		l.projection.read(snap, l.ctx.th)
		l.readCodeBlocks(snap)
		l.st.TextBackgrounds = l.codeBackgrounds()
		l.version, l.ready = snap.Version(), true
		l.ctx.refDefs = ""
		if len(l.projection.blocks) > 0 {
			l.ctx.refDefs = mdxmd.ExtractLinkRefDefs(l.projection.doc.Source())
		}
	}
	if changed || widthChanged {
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
	line := snap.LineOf(head)
	editingImageChanged := false
	if l.editingImage.active && line != l.editingImage.line {
		l.editingImage = liveEditingImage{}
		editingImageChanged = true
	}
	cell := l.cellAt(head)
	if !changed && !widthChanged && !editingImageChanged && line == l.line && cell == l.cell {
		return
	}
	l.line, l.cell = line, cell

	clear(l.replacements)
	replacements := l.replacements[:0]
	for _, mark := range l.projection.markers {
		if mark.image && l.isEditingImageLine(snap.LineOf(mark.Start)) {
			continue
		}
		rep := mark.Replacement
		if mark.task != parser.NoTask {
			rep = l.taskListReplacement(rep, mark.task, mark.taskOffset)
		} else if mark.definition {
			rep = l.definitionListReplacement(rep)
		} else if mark.footnote != "" {
			rep = l.footnoteLabelReplacement(rep, mark.footnote)
		} else if mark.ordered {
			rep = l.orderedListReplacement(rep, mark.dragLine, mark.displayLabel)
		} else if mark.unordered {
			rep = l.unorderedListReplacement(rep, mark.dragLine, mark.depth)
		}
		if mark.formula != "" {
			color := l.textColor(snap.LineOf(mark.Start), l.ctx.th.Text)
			if obj, ok := inlineMathObject(l.ctx.math, color, mark.formula, l.st.Font.Size); ok {
				rep.Width = obj.Width
				rep.Content = func(el ui.Element, _ editor.Replacement) {
					el.Draw(func(p *ui.Painter, r ui.Rect) {
						height := obj.Height + obj.Depth
						r.Y += (r.H - height) / 2
						r.H = height
						obj.Draw(p, r)
					})
				}
			}
		}
		replacements = append(replacements, rep)
	}
	replacements = l.tableReplacements(replacements, cell)

	styles := append([]editor.LineStyle(nil), l.projection.headings...)
	for _, row := range l.grid {
		font := editor.Font{Size: l.ctx.th.FontSize}
		if row.header {
			font.Weight = int(l.ctx.th.StrongWeight)
		}
		styles = append(styles, editor.LineStyle{
			Line:                   row.line,
			Font:                   font,
			LineHeight:             row.height / l.ctx.th.FontSize,
			NoWrap:                 true,
			NoCompositionUnderline: true,
		})
	}
	styleAt := make(map[int]int, len(styles))
	for i, style := range styles {
		styleAt[style.Line] = i
	}
	for _, termLine := range l.projection.defTermLines {
		styleIndex, ok := styleAt[termLine]
		if !ok {
			styleIndex = len(styles)
			styleAt[termLine] = styleIndex
			styles = append(styles, editor.LineStyle{Line: termLine})
		}
		styles[styleIndex].Font = editor.Font{Size: l.ctx.th.FontSize, Weight: int(l.ctx.th.StrongWeight)}
		styles[styleIndex].LineHeight = l.ctx.th.LineHeight
	}
	for _, hiddenLine := range l.projection.hiddenLines {
		if hiddenLine == line {
			continue
		}
		if hiddenLine+1 < snap.LineCount() {
			replacements = append(replacements, editor.Replacement{
				Start: snap.LineStart(hiddenLine),
				End:   snap.LineStart(hiddenLine + 1),
			})
		} else {
			replacements = append(replacements, editor.Replacement{
				Start: snap.LineStart(hiddenLine),
				End:   snap.LineEnd(hiddenLine),
			})
		}
		styleIndex, ok := styleAt[hiddenLine]
		if !ok {
			styleIndex = len(styles)
			styleAt[hiddenLine] = styleIndex
			styles = append(styles, editor.LineStyle{Line: hiddenLine})
		}
		styles[styleIndex].LineHeight = liveCollapsedLineHeight
		styles[styleIndex].Navigation.Skip = true
	}
	quoteInset := liveQuoteInset(l.ctx.th)
	for quoteIndex, quoteLine := range l.projection.quoteLines {
		styleIndex, ok := styleAt[quoteLine]
		if !ok {
			styleIndex = len(styles)
			styleAt[quoteLine] = styleIndex
			styles = append(styles, editor.LineStyle{Line: quoteLine})
		}
		styles[styleIndex].Color = l.ctx.th.QuoteText
		depth := 1
		if n := len(l.projection.quoteDepths); n == len(l.projection.quoteLines) {
			depth = l.projection.quoteDepths[quoteIndex]
		}
		styles[styleIndex].Inset = quoteInset * float32(depth)
	}
	listIndent := l.ctx.th.FontSize * l.ctx.th.ListIndent
	for _, item := range l.projection.listIndents {
		styleIndex, ok := styleAt[item.line]
		if !ok {
			styleIndex = len(styles)
			styleAt[item.line] = styleIndex
			styles = append(styles, editor.LineStyle{Line: item.line})
		}
		styles[styleIndex].Inset += listIndent * float32(item.depth)
	}
	for index, row := range l.grid {
		header := l.grid[index-row.index]
		if header.maxScrollX() >= 1 {
			style := &styles[styleAt[row.line]]
			style.ClipLeft, style.ClipWidth = style.Inset, header.viewport
			style.Inset -= header.scrollX
		}
	}
	blankLines := l.projection.blankLines
	quoteLines := l.projection.quoteLines
	insertFirst, insertLast := liveBlockInsertLines(snap, l.blockInsert)
	compactImageGaps := l.compactImageGapLines(snap)
	previousStyles := l.st.LineStyles()
	isEditableBlank := func(style editor.LineStyle) bool {
		return style.LineHeight == l.st.LineHeight && !style.Navigation.Skip
	}
	inPending := func(line int) bool {
		return pendingFrom >= 0 && pendingFrom <= line && line <= pendingTo
	}
	l.blankSeparators = l.blankSeparators[:0]
	gapEnd := 0
	separatorHeight := liveBlankLineHeight
	beforeBlock := false
	leadingBlockGap := false
	blockGapHeight := float32(0)
	for i, blankLine := range blankLines {
		if i == gapEnd {
			gapEnd = i + 1
			for gapEnd < len(blankLines) && blankLines[gapEnd] == blankLines[gapEnd-1]+1 {
				gapEnd++
			}
			blockGapHeight = 0
			last := blankLines[gapEnd-1]
			separatorHeight = liveBlankLineHeight
			quote := sort.SearchInts(quoteLines, blankLine-1)
			if quote+1 < len(quoteLines) && quoteLines[quote] == blankLine-1 && quoteLines[quote+1] == last+1 {
				separatorHeight = liveQuoteGapHeight
			}
			row := l.tableRowAt(last + 1)
			beforeTable := row >= 0 && l.grid[row].header
			beforeImage := l.imageStartsAt(snap, last+1)
			beforeBlock = beforeTable || beforeImage
			leadingBlockGap = blankLine == 0 && beforeBlock
			if beforeBlock && l.projection.contentLines.contains(blankLine) {
				// 块前跳过的分隔行共享一段间距，正文和正在编辑的空行保留原高度
				skipped := 0
				for n := blankLine; n <= last; n++ {
					if (n == line && !leadingBlockGap) || inPending(n) {
						continue
					}
					at := sort.Search(len(previousStyles), func(i int) bool { return previousStyles[i].Line >= n })
					if at < len(previousStyles) && previousStyles[at].Line == n && isEditableBlank(previousStyles[at]) {
						continue
					}
					skipped++
				}
				height := liveCollapsedLineHeight
				blockGapHeight = height / float32(max(1, skipped))
			}
		}
		compactImageGap := compactImageGaps[blankLine]
		deleteGap := l.blockDeleteLanding.gapAt(blankLine)
		if compactImageGap || blankLine == insertFirst || blankLine == insertLast || deleteGap > 0 && blankLine != line {
			styleIndex, ok := styleAt[blankLine]
			if !ok {
				styleIndex = len(styles)
				styleAt[blankLine] = styleIndex
				styles = append(styles, editor.LineStyle{Line: blankLine})
			}
			style := &styles[styleIndex]
			style.Navigation.Skip = true
			style.LineHeight = 1 / l.st.Font.Size
			if compactImageGap {
				style.LineHeight = liveCollapsedLineHeight
			} else if deleteGap > 0 {
				style.LineHeight = deleteGap
			}
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		for len(previousStyles) > 0 && previousStyles[0].Line < blankLine {
			previousStyles = previousStyles[1:]
		}
		previous := len(previousStyles) > 0 && previousStyles[0].Line == blankLine
		// 已经可编辑的空行在上方输入正文后依旧是普通空行
		keepEditable := previous && isEditableBlank(previousStyles[0]) || inPending(blankLine)
		styleIndex, ok := styleAt[blankLine]
		if !ok {
			styleIndex = len(styles)
			styleAt[blankLine] = styleIndex
			styles = append(styles, editor.LineStyle{Line: blankLine})
		}
		style := &styles[styleIndex]
		if keepEditable {
			style.Navigation.Skip = false
			style.LineHeight = l.st.LineHeight
			continue
		}
		if blankLine == line && !leadingBlockGap {
			continue
		}
		if blankLine != line && l.tableEndsAt(blankLine-1) {
			// Markdown 分隔行只保留最小间距，正文光标贴近表格
			style.Navigation.Skip = true
			style.LineHeight = 1 / l.st.Font.Size
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		style.Navigation.Skip = l.projection.contentLines.contains(blankLine) && !keepEditable
		style.LineHeight = l.st.LineHeight
		if leadingBlockGap && blankLine > 0 && blankLine != line && previous && previousStyles[0].Navigation.Skip {
			// 清空块前的正文时，原来的分隔行仍保持紧凑
			style.Navigation.Skip = true
			style.LineHeight = previousStyles[0].LineHeight
			l.blankSeparators = append(l.blankSeparators, blankLine)
			continue
		}
		if !style.Navigation.Skip {
			continue
		}
		l.blankSeparators = append(l.blankSeparators, blankLine)
		if blockGapHeight > 0 {
			style.LineHeight = blockGapHeight
			continue
		}
		lastInGap := i+1 == gapEnd
		// An existing full-height blank keeps its height when typing makes it a separator.
		wasFullHeight := previous && previousStyles[0].LineHeight == l.st.LineHeight
		if lastInGap && !wasFullHeight {
			style.LineHeight = separatorHeight
		}
	}

	clear(l.blocks)
	blocks := l.blocks[:0]
	blockLine := -1
	for _, block := range l.projection.blocks {
		startLine, lastLine := snap.LineOf(block.start), snap.LineOf(block.end)
		if len(block.images.Items) > 0 && l.isEditingImageLine(startLine) && startLine == lastLine {
			continue
		}
		if code, ok := l.codeAtLine(startLine); ok && block.kind == parser.CodeBlock {
			styles, replacements, blocks = l.layoutCodeBlock(snap, code, styles, replacements, blocks)
			continue
		}
		first, after := snap.LineStart(startLine), snap.LineStart(lastLine+1)
		if len(block.images.Items) > 0 && lastLine == snap.LineCount()-1 {
			// 文末没有换行时，编辑器会保留图片源码的最后一行
			styles = append(styles, editor.LineStyle{Line: lastLine, LineHeight: 1 / l.st.Font.Size})
		}
		interactive := len(block.images.Items) > 0 ||
			block.kind == parser.MathBlock ||
			block.kind == parser.HTMLBlock ||
			block.kind == parser.Frontmatter ||
			block.kind == parser.CodeBlock ||
			block.kind == parser.ThematicBreak
		view := editor.Block{Line: startLine, Height: 30, Label: l10n.T("渲染内容"), Interactive: interactive}
		if startLine <= line && line <= lastLine {
			blockLine = line
		}
		replacements = append(replacements, editor.Replacement{Start: first, End: max(after, block.end)})
		view.Content = func(el ui.Element, _ editor.Block) {
			el.Style(s.Width(s.Fill))
			if interactive && len(block.images.Items) == 0 {
				el.Focusable().FocusRing(false)
			}
			var quotePad float32
			if quote, quoted := l.projection.quoteAt(startLine); quoted {
				quotePad = quoteInset * float32(quote.depth)
				el.Style(s.PaddingLeft(quotePad))
			}
			if block.supportsBottomSelect() && l.blockSelectionGen != nil {
				gen := l.blockSelectionGen
				radius := l.ctx.th.CodeBlockRadius
				if block.isHTMLTable() {
					radius = liveTableRadius
				} else if block.kind == parser.MathBlock {
					radius = appPalette.CardRadius
				}
				ui.Watch(gen.Get, func(_, _ uint64) { el.Repaint() })
				el.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
					if selected, ok := l.activeBlockSelection(l.st.Buffer.Snapshot()); ok && selected.kind == liveSelectBlock && selected.blockStart == block.start {
						frame := bounds
						frame.X += quotePad
						frame.W = max(0, frame.W-quotePad)
						p.Border(frame, l.ctx.th.Link, 2, radius)
					}
				})
			}
			el.Children(func() {
				l.renderBlock(block)
			})
		}
		blocks = append(blocks, view)
	}

	blocks = l.addTableMargins(snap, blocks)
	blocks = l.blockDeleteLanding.addSpace(blocks)
	l.blocks = append(blocks, liveBottomPadding(snap.LineCount()-1))
	l.replacements = replacements
	l.setTableMotionStyles(styles)
	l.st.SetReplacements(replacements)
	// 光标移动时保留图片控件，避免双击被拆成两次单击
	if changed || widthChanged || editingImageChanged {
		l.setTableMotionBlocks()
	}
	l.blockLine = blockLine
}

func (b liveBlock) isHTMLTable() bool {
	return b.kind == parser.HTMLBlock && strings.HasPrefix(strings.ToLower(strings.TrimSpace(b.text)), "<table")
}

func (l *liveReader) codeBackgrounds() []editor.TextBackground {
	if len(l.projection.codeSpans) == 0 {
		return nil
	}
	out := make([]editor.TextBackground, 0, len(l.projection.codeSpans))
	for _, span := range l.projection.codeSpans {
		out = append(out, editor.TextBackground{
			Start:  span.start,
			End:    span.end,
			Color:  l.ctx.th.CodeBackground,
			Radius: 4,
			PadX:   2,
			PadY:   1.5,
		})
	}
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

func (l *liveReader) renderBlock(b liveBlock) {
	if len(b.images.Items) > 0 {
		l.renderLiveImages(b)
		return
	}
	if b.kind == parser.MathBlock {
		l.renderLiveMathBlock(b)
		return
	}
	if b.kind == parser.CodeBlock {
		if diagram, ok := extractMermaidBlockSource(b.text); ok {
			l.renderLiveMermaidBlock(b, diagram)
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
	return l.listReplacement(rep, line, l10n.F("拖动有序列表项 %s", label), width, 20, 6, func(badge ui.Element) {
		badge.Children(func() {
			ui.Text(label).Style(textStyle, s.TextColor(color)).Unselectable()
		})
	})
}

func (l *liveReader) unorderedListReplacement(rep editor.Replacement, line int, depth int) editor.Replacement {
	return l.listReplacement(rep, line, l10n.T("拖动无序列表项"), 20, 20, 10, func(badge ui.Element) {
		badge.Children(func() {
			listBulletDotView(depth)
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
	rep.Content = func(el ui.Element, current editor.Replacement) {
		offset := current.Start + relOffset
		isChecked := func() bool {
			_ = l.st.Version()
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
				l.toggleTaskCheckbox(offset)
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
	l.st.Buffer.Edit(editor.Edit{Start: offset, End: offset + 1, Text: next})
	l.st.Select(sel.Anchor, sel.Head)
	l.st.SetScrollY(scroll)
	l.st.Refresh()
}

func (l *liveReader) listReplacement(rep editor.Replacement, line int, label string, width, height, radius float32, draw func(ui.Element)) editor.Replacement {
	rep.Text = ""
	rep.Width = width + 8
	rep.AccessWidth = width
	rep.Label = label
	rep.Interactive = true
	rep.CaretAfter = true
	rep.Content = func(el ui.Element, current editor.Replacement) {
		el.Role(ui.RoleButton).KeepFocus().Style(s.Justify(s.Center)).OnPointer(func(ev ui.PointerEvent) {
			l.dragHandlePointer(liveLines{line, line}, current.End, ev)
		}).Children(func() {
			badge := ui.Box().Style(
				s.Width(width),
				s.Height(height),
				s.NoShrink(true),
				s.Radius(radius),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorDefault),
				s.Hover(s.Background(ld("#E4E4E4", "#32343C"))),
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

func (l *liveReader) dragHandlePointer(lines liveLines, at int, ev ui.PointerEvent) {
	if ev.Button != 0 {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if l.st.ReadOnly {
			return
		}
		y := l.lineY(lines.first) + ev.Y
		l.beginBlockDrag(lines, at, y, false)
		l.drag.windowTop = ev.Window.Y - y
	case ui.PointerMove:
		l.moveBlockDrag(ev.Window.Y - l.drag.windowTop)
	case ui.PointerRelease:
		l.endBlockDrag(ev.Window.Y-l.drag.windowTop, false)
	case ui.PointerCancel:
		l.endBlockDrag(0, true)
	}
}

func (l *liveReader) quotePointer(ev editor.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	switch ev.Kind {
	case editor.InputPointerDown:
		if l.st.ReadOnly || ev.Mods != 0 || len(l.projection.quotes) == 0 {
			return false
		}
		line := l.lineAtY(ev.Y)
		for _, candidate := range [...]int{line, line - 1, line + 1} {
			quote, ok := l.projection.quoteAt(candidate)
			if !ok {
				continue
			}
			rail := l.quoteRail(quote)
			rail.X -= 2
			rail.W += 4
			if !rail.Contains(ui.Point{X: ev.X, Y: ev.Y}) {
				continue
			}
			snap := l.st.Buffer.Snapshot()
			at := min(max(line, quote.first), quote.last)
			prefix, _, _ := quoteLineContent(snap.Line(at))
			l.beginBlockDrag(quote.liveLines, snap.LineStart(at)+len(prefix), ev.Y, true)
			return true
		}
	case editor.InputPointerMove:
		if l.drag.active && l.drag.quote {
			l.moveBlockDrag(ev.Y)
			return true
		}
	case editor.InputPointerUp:
		if l.drag.active && l.drag.quote {
			l.endBlockDrag(ev.Y, ev.Canceled)
			return true
		}
	}
	return false
}

func (l *liveReader) beginBlockDrag(from liveLines, at int, y float32, quote bool) {
	l.drag = liveBlockDrag{
		active: true, quote: quote, from: from, fromOffset: at, targetLine: from.first,
		pressY: y, version: l.st.Buffer.Version(),
	}
}

func (l *liveReader) dragLineAt(y float32) int {
	if delta := y - l.drag.pressY; -liveBlockDragSlop < delta && delta < liveBlockDragSlop {
		return l.drag.from.first
	}
	return l.lineAtY(y)
}

func (l *liveReader) moveBlockDrag(y float32) {
	if l.drag.active {
		if target := l.dragLineAt(y); target != l.drag.targetLine {
			l.drag.targetLine = target
			l.invalidateDrag()
		}
	}
}

func (l *liveReader) endBlockDrag(y float32, canceled bool) {
	if !l.drag.active {
		return
	}
	l.drag.active = false
	l.invalidateDrag()
	if canceled || l.drag.version != l.st.Buffer.Version() {
		return
	}
	line := l.dragLineAt(y)
	if l.drag.from.contains(line) {
		l.st.Select(l.drag.fromOffset, l.drag.fromOffset)
		l.st.Refresh()
		return
	}
	target := l.dropLines(line)
	l.reorderBlocks(l.drag.from.first, l.drag.from.last, target.first, target.last)
}

func (l *liveReader) dropLines(line int) liveLines {
	if quote, ok := l.projection.quoteAt(line); ok {
		return quote.liveLines
	}
	if code, ok := l.projection.codeAtLine(l.st.Buffer.Snapshot(), line); ok {
		return code
	}
	return liveLines{line, line}
}

func (l *liveReader) invalidateDrag() {
	if l.dragSignal != nil {
		l.dragSignal.Set(l.dragSignal.Peek() + 1)
	}
}

func (l *liveReader) lineAtY(y float32) int {
	first, last := l.st.VisibleLines()
	last = min(last, l.st.Buffer.LineCount()-1)
	if first >= last {
		return max(first, 0)
	}
	scrollY := l.st.ScrollY()
	return first + sort.Search(last-first, func(i int) bool {
		return l.st.LineTop(first+i+1) > scrollY+float64(y)
	})
}

func (l *liveReader) reorderBlocks(fromFirst, fromLast, targetFirst, targetLast int) {
	snap := l.st.Buffer.Snapshot()
	snapFirst, snapLast := min(fromFirst, targetFirst), max(fromLast, targetLast)
	if fromFirst > fromLast || targetFirst > targetLast ||
		fromFirst <= targetLast && targetFirst <= fromLast {
		return
	}
	first, last := snapFirst, snapLast
	start := snap.LineStart(first)
	end := snap.LineEnd(last)
	if last+1 < snap.LineCount() {
		end = snap.LineStart(last + 1)
	}
	lines := strings.Split(snap.Slice(start, end), "\n")
	fromAt, fromTo := fromFirst-first, fromLast-first+1
	targetAt, targetTo := targetFirst-first, targetLast-first+1
	fromLines := append([]string(nil), lines[fromAt:fromTo]...)
	targetLines := append([]string(nil), lines[targetAt:targetTo]...)
	var reordered []string
	if fromFirst < targetFirst {
		reordered = append(reordered, lines[:fromAt]...)
		reordered = append(reordered, targetLines...)
		reordered = append(reordered, lines[fromTo:targetAt]...)
		reordered = append(reordered, fromLines...)
		reordered = append(reordered, lines[targetTo:]...)
	} else {
		reordered = append(reordered, lines[:targetAt]...)
		reordered = append(reordered, fromLines...)
		reordered = append(reordered, lines[targetTo:fromAt]...)
		reordered = append(reordered, targetLines...)
		reordered = append(reordered, lines[fromTo:]...)
	}
	l.st.Select(start, end)
	l.st.Insert(strings.Join(reordered, "\n"))
	l.st.Select(start, start)
	l.st.Refresh()
}

func (l *liveReader) drawDragLine(p *ui.Painter, bounds ui.Rect) {
	if !l.drag.active || l.drag.from.contains(l.drag.targetLine) {
		return
	}
	target := l.dropLines(l.drag.targetLine)
	y := bounds.Y + l.lineBottom(target.last)
	if target.first < l.drag.from.first {
		y = bounds.Y + l.lineY(target.first)
	}
	p.Clip(bounds, 0, func() {
		p.Fill(
			ui.Rect{X: bounds.X + 12, Y: y - 1.5, W: bounds.W - 24, H: 3},
			ld("#8CC8FF", "#60A5FA"),
			1.5,
		)
	})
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
			p.Fill(rail, l.ctx.th.QuoteBar, rail.W/2)
		}
	})
}

func (l *liveReader) input(ev editor.InputEvent) bool {
	deferEdit := l.canDeferPlainEdit(ev)
	if l.deferVersion != 0 && !deferEdit &&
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
	if ev.Kind != editor.InputPointerMove && ev.Kind != editor.InputScroll {
		l.tableDelete = liveTableDeletePress{}
		l.emptyCodeDelete = liveEmptyCodeDelete{}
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
	if l.imageInput(ev) {
		return true
	}
	if l.listIndent(ev) {
		return true
	}
	if l.keepCaretInEmptyQuote(ev) || l.quotePointer(ev) ||
		l.navigateInactiveTableCell(ev) || l.tableInput(ev, previousDelete) {
		return true
	}
	if l.deleteTrackedBlockSeparator(ev) {
		return true
	}
	if l.codeInput(ev, previousCodeDelete) {
		return true
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
		if l.quoteEnter() || l.createTableOnEnter() {
			return true
		}
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyDelete && ev.Mods == 0 {
		if l.deleteHeadingHash() || l.deleteEmptyQuote(true) {
			return true
		}
		if l.keepsQuoteMarker() || l.deleteInlineSyntax(ev) || l.moveAcrossInlineMarker(ev) || l.protectMarkerBoundary(ev) {
			return true
		}
	}
	if ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyBackspace && ev.Mods == 0 {
		if l.backspaceAfterQuote() || l.deleteEmptyQuote(true) || l.quoteMarkerAtCaret() || l.deleteHeadingHash() ||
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
		l.st.InputCommand(ev) == editor.Paste && strings.TrimSpace(ui.Current().Clipboard().Text()) != "" {
		sel := l.st.Selection()
		l.keepBlocksAroundBlankLine(sel.Anchor, sel.Head)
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
			line := snap.LineOf(sel.Head)
			if !l.preserveBlank || l.preserveBlankVersion == snap.Version() {
				l.preserveBlank = true
				l.preserveBlankFrom = line
				l.preserveBlankVersion = snap.Version()
			} else {
				l.preserveBlankFrom = min(l.preserveBlankFrom, line)
			}
		}
	}
	return false
}

func (l *liveReader) headingNavigation(line int) editor.LineNavigation {
	headings := l.projection.headings
	i := sort.Search(len(headings), func(i int) bool { return headings[i].Line >= line })
	if i < len(headings) && headings[i].Line == line {
		return headings[i].Navigation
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
		l.st.Select(snap.LineStart(line), snap.LineEnd(line))
		l.st.Insert("\n")
		return true
	}
	for prev := line - 1; prev >= quote.first; prev-- {
		if prefix, _, ok = quoteLineContent(snap.Line(prev)); ok {
			l.st.Insert("\n" + strings.TrimRight(prefix, " \t") + " ")
			return true
		}
	}
	return false
}

func (l *liveReader) keepsQuoteMarker() bool {
	if !l.ready || len(l.st.Selections()) != 1 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	if _, quoted := l.projection.quoteAt(line); !quoted {
		return false
	}
	start, content, ok := quoteLineContent(snap.Line(line))
	return ok && sel.Head == snap.LineStart(line)+len(start) && strings.TrimSpace(content) != ""
}

func (l *liveReader) backspaceAfterQuote() bool {
	if l.st.ReadOnly || len(l.projection.quotes) == 0 {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor != sel.Head {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	line := snap.LineOf(sel.Head)
	if line < 2 || sel.Head != snap.LineStart(line) || sel.Head != snap.LineEnd(line) || snap.Line(line-1) != "" {
		return false
	}
	quote, ok := l.projection.quoteAt(line - 2)
	if !ok || quote.last != line-2 || len(l.st.Selections()) != 1 {
		return false
	}
	// Remove both newlines around the separator inserted when leaving a quote.
	l.st.Select(snap.LineEnd(quote.last), sel.Head)
	return l.st.Run(editor.Backspace)
}

func (l *liveReader) clearQuoteLine(snap editor.Snapshot, line int) bool {
	l.st.Select(snap.LineStart(line), snap.LineEnd(line))
	return l.st.Run(editor.Delete)
}

func (l *liveReader) deleteEmptyQuote(wholeBlock bool) bool {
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
	if quote.first == quote.last || !wholeBlock && line == quote.first {
		return l.clearQuoteLine(snap, line)
	}
	if !wholeBlock {
		l.st.Select(snap.LineEnd(line-1), snap.LineEnd(line))
		return l.st.Run(editor.Backspace)
	}
	allEmpty := true
	for current := quote.first; current <= quote.last; current++ {
		if _, text, marked := quoteLineContent(snap.Line(current)); !marked || strings.TrimSpace(text) != "" {
			allEmpty = false
			break
		}
	}
	if allEmpty {
		l.st.Select(snap.LineStart(quote.first), snap.LineStart(quote.last+1))
		return l.st.Run(editor.Delete)
	}
	// 引用内的空续行整行移除，避免在已有段间空行前再留一行
	l.st.Select(snap.LineEnd(line-1), snap.LineEnd(line))
	return l.st.Run(editor.Delete)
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

func quotePrefixDepth(prefix string) int {
	return strings.Count(prefix, ">")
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

func lineStrings(snap editor.Snapshot, first, last int) []string {
	lines := make([]string, 0, last-first)
	for line := first; line < last; line++ {
		lines = append(lines, snap.Line(line))
	}
	return lines
}

func (l *liveReader) navigateInactiveTableCell(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputPointerDown || ev.Button != 0 || ev.Clicks != 1 || ev.Mods != 0 {
		return false
	}
	for index, row := range l.grid {
		if len(row.cells) == 0 {
			continue
		}
		headerIndex := index - row.index
		if headerIndex < 0 || headerIndex >= len(l.grid) {
			continue
		}
		header := l.grid[headerIndex]
		left, ok := l.tableLeft(header)
		if !ok {
			continue
		}
		top := l.tableRowY(row)
		if header.maxScrollX() >= 1 {
			clipLeft := left + header.scrollX
			if ev.X < clipLeft || ev.X >= clipLeft+header.viewport {
				continue
			}
		}
		for col, cell := range row.cells {
			if l.cell == cell.liveRange && l.cell != (liveRange{}) && cell.displayEnd > cell.start {
				left += cell.width
				continue
			}
			if ev.X < left || ev.X >= left+cell.width || ev.Y < top || ev.Y >= top+row.height {
				left += cell.width
				continue
			}
			if cell.empty && cell.displayEnd == cell.start {
				if l.materializeMissingTableCell(row, col) {
					return true
				}
				return false
			}
			at := cell.caretAt(ev.X-left-row.padX, ev.Y-top-row.padY)
			l.st.Select(at, at)
			return true
		}
		if len(row.cells) < len(header.columnWidths) && ev.Y >= top && ev.Y < top+row.height && ev.X >= left {
			for col := len(row.cells); col < len(header.columnWidths); col++ {
				w := header.columnWidths[col]
				if ev.X < left+w || col == len(header.columnWidths)-1 {
					if l.materializeMissingTableCell(row, col) {
						return true
					}
					break
				}
				left += w
			}
		}
	}
	return false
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
	l.st.Buffer.Edit(editor.Edit{Start: insertAt, End: snap.LineEnd(row.line), Text: text})
	l.st.Select(caret, caret)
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

func (l *liveReader) shortcutSettings() settings.Settings {
	if l.getSettings != nil {
		return l.getSettings()
	}
	return settings.Default()
}

// formatShortcut dispatches configurable Markdown syntax shortcuts.
func (l *liveReader) formatShortcut(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown || l.st.ReadOnly || len(l.st.Selections()) != 1 {
		return false
	}
	st := l.shortcutSettings()
	if id, ok := matchShortcutAction(st, ev.Mods, ev.Key); ok && !isViewAction(id) {
		return l.executeMarkdownAction(id)
	}
	// Preserve Ctrl+I / Ctrl+E shortcuts on macOS when default bindings are active.
	if ev.Mods == ui.Ctrl {
		if ev.Key == ui.KeyI && !st.IsShortcutModified(settings.ActionItalic) {
			return l.executeMarkdownAction(settings.ActionItalic)
		}
		if ev.Key == ui.KeyE && !st.IsShortcutModified(settings.ActionInlineCode) {
			return l.executeMarkdownAction(settings.ActionInlineCode)
		}
	}
	return false
}

// collapseOutOfInlineFormat puts an arrow key that collapses a selected
// formatted span's content outside its hidden delimiters.
func (l *liveReader) collapseOutOfInlineFormat(ev editor.InputEvent) bool {
	if ev.Kind != editor.InputKeyDown || ev.Mods != 0 || len(l.st.Selections()) != 1 {
		return false
	}
	if ev.Key != ui.KeyLeft && ev.Key != ui.KeyRight {
		return false
	}
	sel := l.st.Selection()
	if sel.Anchor == sel.Head {
		return false
	}
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	for _, span := range l.projection.inlineSpans {
		if span.start != start || span.end != end {
			continue
		}
		at, ok := l.inlineFormatEdge(span, ev.Key == ui.KeyRight)
		if !ok {
			continue
		}
		l.st.Select(at, at)
		return true
	}
	return false
}

func (l *liveReader) inlineFormatEdge(span liveRange, after bool) (int, bool) {
	at := span.start
	if after {
		at = span.end
	}
	moved := false
	for {
		next := at
		for _, mark := range l.projection.markers {
			if !mark.inline || mark.Start >= mark.End {
				continue
			}
			if after && mark.ClickAfter && mark.Start == at {
				next = mark.End
				break
			}
			if !after && !mark.ClickAfter && mark.End == at {
				next = mark.Start
				break
			}
		}
		if next == at {
			break
		}
		at = next
		moved = true
	}
	return at, moved
}

type liveFormatSpec struct {
	kind        liveFormatKind
	left, right string
}

func (l *liveReader) toggleFormat(spec liveFormatSpec) bool {
	sel := l.st.Selection()
	start, end := min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)
	if start == end {
		if span, ok := l.formatSpanAt(spec.kind, start); ok {
			return l.removeFormatSpan(span, spec, start, start)
		}
		l.st.Insert(spec.left + spec.right)
		l.st.Select(start+len(spec.left), start+len(spec.left))
		return true
	}
	if span, ok := l.formatSpanContaining(spec.kind, start, end); ok {
		return l.removeFormatSpan(span, spec, start, end)
	}
	start, end = l.wrapFormatRange(start, end)
	if start >= end {
		return false
	}
	snap := l.st.Buffer.Snapshot()
	var inner strings.Builder
	pos := start
	for _, r := range l.containedFormatDelimiters(spec.kind, start, end) {
		if r.start < pos {
			continue
		}
		inner.WriteString(snap.Slice(pos, r.start))
		pos = r.end
	}
	inner.WriteString(snap.Slice(pos, end))
	content := inner.String()
	l.st.Select(start, end)
	l.st.Insert(spec.left + content + spec.right)
	l.st.Select(start+len(spec.left), start+len(spec.left)+len(content))
	return true
}

// wrapFormatRange keeps a new format outside any partially selected
// inline span so its markers do not cross existing delimiters.
func (l *liveReader) wrapFormatRange(start, end int) (int, int) {
	s, e := l.projection.visibleSourceRange(start, end)
	for changed := true; changed; {
		changed = false
		for _, syntax := range l.projection.inlineSyntax {
			full := syntax.full
			if full.end <= s || e <= full.start {
				continue
			}
			if full.start < s && e < full.end {
				continue
			}
			if s <= full.start && full.end <= e {
				continue
			}
			s = min(s, full.start)
			e = max(e, full.end)
			changed = true
		}
	}
	return s, e
}

// containedFormatDelimiters returns the delimiters of target-format spans
// wholly inside a wrap range so they can be merged into one span.
func (l *liveReader) containedFormatDelimiters(kind liveFormatKind, start, end int) []liveRange {
	src := l.st.Buffer.Snapshot().String()
	var out []liveRange
	for _, span := range l.formatSpans(kind) {
		full := span.full
		if full.start < start || full.end > end {
			continue
		}
		open, close := liveFormatSpanEdges(src, full, kind)
		if open == 0 || close == 0 || full.start+open >= full.end-close {
			continue
		}
		out = append(out, liveRange{full.start, full.start + open}, liveRange{full.end - close, full.end})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

func (l *liveReader) formatSpanAt(kind liveFormatKind, at int) (liveRange, bool) {
	va := l.projection.visibleOffset(at)
	for _, span := range l.formatSpans(kind) {
		if span.visible.start <= va && va <= span.visible.end {
			return span.full, true
		}
	}
	return liveRange{}, false
}

func (l *liveReader) formatSpanContaining(kind liveFormatKind, start, end int) (liveRange, bool) {
	vs, ve := l.projection.visibleOffset(start), l.projection.visibleOffset(end)
	if vs >= ve {
		return liveRange{}, false
	}
	for _, span := range l.formatSpans(kind) {
		if span.visible.start <= vs && ve <= span.visible.end {
			return span.full, true
		}
	}
	return liveRange{}, false
}

func (l *liveReader) formatSpans(kind liveFormatKind) []liveFormatRange {
	switch kind {
	case liveFormatBold:
		return l.projection.formats.bold
	case liveFormatItalic:
		return l.projection.formats.italic
	case liveFormatCode:
		return l.projection.formats.code
	case liveFormatStrike:
		return l.projection.formats.strike
	}
	return nil
}

func liveFormatSpanEdges(src string, span liveRange, kind liveFormatKind) (int, int) {
	open, close := 0, 0
	openChar := byte(0)
	if span.start < span.end {
		openChar = src[span.start]
	}
	limit := 1
	switch kind {
	case liveFormatBold, liveFormatStrike, liveFormatCode:
		limit = 2
	case liveFormatItalic:
		limit = 1
	}
	if kind == liveFormatCode {
		limit = span.end - span.start
	}
	for span.start+open < span.end && src[span.start+open] == openChar && open < limit {
		open++
	}
	if kind == liveFormatCode {
		limit = open
	}
	for span.end-close-1 >= span.start && src[span.end-close-1] == openChar && close < limit {
		close++
	}
	return open, close
}

func (l *liveReader) removeFormatSpan(span liveRange, spec liveFormatSpec, start, end int) bool {
	snap := l.st.Buffer.Snapshot()
	open, close := liveFormatSpanEdges(snap.String(), span, spec.kind)
	innerStart, innerEnd := span.start+open, span.end-close
	if open == 0 || close == 0 || innerStart >= innerEnd {
		return false
	}
	inner := snap.Slice(innerStart, innerEnd)
	newStart := liveFormatRemoveOffset(start, span, open, close)
	newEnd := liveFormatRemoveOffset(end, span, open, close)
	l.st.Select(span.start, span.end)
	l.st.Insert(inner)
	l.st.Select(newStart, newEnd)
	return true
}

// liveFormatRemoveOffset maps an offset before removing a format's
// delimiters to the same visible position afterwards.
func liveFormatRemoveOffset(at int, span liveRange, open, close int) int {
	innerStart, innerEnd := span.start+open, span.end-close
	switch {
	case at <= span.start:
		return at
	case at < innerStart:
		return span.start
	case at <= innerEnd:
		return span.start + (at - innerStart)
	case at < span.end:
		return span.start + (innerEnd - innerStart)
	default:
		return at - open - close
	}
}

type liveFormatKind uint8

const (
	liveFormatBold liveFormatKind = iota
	liveFormatItalic
	liveFormatCode
	liveFormatStrike
)

const (
	selectionToolbarHeight     float32 = 34
	selectionToolbarButtonSize float32 = 24
	selectionToolbarIconSize   float32 = 16
	selectionToolbarPadding    float32 = 4
	selectionToolbarGap        float32 = 2
	selectionToolbarWidth      float32 = 4*selectionToolbarButtonSize + 3*selectionToolbarGap + 2*selectionToolbarPadding
)

var (
	selectionToolbarBackground        = ld("#F3F2EF", "#262629")
	selectionToolbarBorder            = ld("#E7E6E3", "#38383D")
	selectionToolbarHoverBackground   = ld("#E6E5E2", "#323237")
	selectionToolbarPressedBackground = ld("#DFDEDB", "#3C3C42")
	selectionToolbarIcon              = ld("#6E6D68", "#A1A1A6")
	selectionToolbarActiveBackground  = ld("#45433D", "#F5F5F7")
	selectionToolbarActiveHover       = ld("#535248", "#FFFFFF")
	selectionToolbarActivePressed     = ld("#4F4E48", "#D1D1D6")
	selectionToolbarActiveIcon        = ld("#F3F2EF", "#1C1C1E")
	selectionToolbarEnterMotion       = s.Of(
		ui.Animate(&ui.Transition{
			Pose:      true,
			Opacity:   true,
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.14}},
		}),
		s.Enter(s.Translate(0, 4), s.Opacity(0)),
	)
)

// formatActive reports whether the selection is wholly inside one span
// of the given format.
func (l *liveReader) formatActive(kind liveFormatKind, start, end int) bool {
	if start >= end {
		return false
	}
	vs, ve := l.projection.visibleOffset(start), l.projection.visibleOffset(end)
	if vs >= ve {
		return false
	}
	for _, span := range l.formatSpans(kind) {
		if span.visible.start <= vs && ve <= span.visible.end {
			return true
		}
	}
	return false
}

func (l *liveReader) mount(c *ui.Context, editorEl ui.Element, readerWidth func() float32, immersive *ui.Animated, scroll *ui.Signal[float32]) {
	l.focusEditor = func() { editorEl.Focus(ui.FocusOptions{PreventScroll: true}) }
	l.ctx.onMediaLoad = func() {
		if l.hasTableImage() {
			l.ready = false
			l.update(c, l.st.Buffer.Snapshot(), l.st.Selection().Head)
		}
		l.st.Refresh()
	}
	l.mountTableMotion(editorEl)
	l.mountImageMotion(editorEl)
	size := editorEl.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(width, prev float32) {
		if width <= 0 || width == prev {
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
	ui.Watch(drag.Get, func(_, _ uint64) { editorEl.Repaint() })
	var cancel func()
	var refresh func()
	l.flushDeferred = func() {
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
		if now.Head != prev.Head {
			l.revealTableCaret(snap.LineOf(now.Head), now.Head)
		}
		selectingImage := false
		_, selectedBlock := l.activeBlockSelection(snap)
		onOpaqueBlock := selectedBlock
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
	ui.OnCleanup(func() {
		l.focusEditor = nil
		l.ctx.onMediaLoad = l.st.Refresh
		l.dragSignal = nil
		if refresh != nil {
			refresh()
		}
		if cancel != nil {
			cancel()
		}
		l.st.Theme = original
		if cursorHidden {
			l.st.CursorShape = textCursor
		}
		l.blockInsertGen = nil
		l.blockSelectionGen = nil
		l.imageDeleteGen = nil
		l.detach()
	})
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
				title, start, end string
				kind              liveFormatKind
				icon              *ui.SVG
			}{
				{"加粗", "**", "**", liveFormatBold, iconFormatBold},
				{"斜体", "*", "*", liveFormatItalic, iconFormatItalic},
				{"行内代码", "`", "`", liveFormatCode, iconFormatCode},
				{"删除线", "~~", "~~", liveFormatStrike, iconFormatStrike},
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
					l.toggleFormat(liveFormatSpec{kind: tool.kind, left: tool.start, right: tool.end})
				})
			}
		})
	})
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
				drawEditorRangeRule(p, l.st, bounds, start, snap.Slice(start, end), 0, end-start, color, .55)
			}
		}
	})
}
