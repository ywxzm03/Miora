package ui

import (
	"crypto/sha256"
	"html"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui/markdown/parser"

	mdxmd "github.com/ywxzm03/Miora/internal/markdown"
)

type liveRange struct{ start, end int }

func (r liveRange) contains(at int) bool { return r.start <= at && at < r.end }

func (r liveRange) containsCaret(at int) bool { return r.start <= at && at <= r.end }

type liveLines struct{ first, last int }

func (r liveLines) contains(line int) bool { return r.first <= line && line <= r.last }

type liveQuote struct {
	liveLines
	depth int
	alert parser.Alert
}

type liveListIndent struct {
	line  int
	depth int
}

type liveMarkerFlags uint16

const (
	markerCaretAfter liveMarkerFlags = 1 << iota
	markerClickAfter
	markerSpace
	markerOrdered
	markerUnordered
	markerSynthetic
	markerCanIndent
	markerDefinition
	markerInline
	markerCode
	markerImage
	markerTask
	markerHasText
	markerHasFormula
	markerHasFootnote
	markerHasAlert
)

// liveMarker 采用 24 字节无指针紧凑布局，仅特殊标记分配外置扩展槽以降低大文档常驻内存
type liveMarker struct {
	Start, End int
	flags      liveMarkerFlags
	extra      int32 // 0 表示无扩展字段；>0 对应 projection.markerExtras[extra-1]
}

type liveMarkerExtra struct {
	text         string
	parentIndent int
	unindentNum  int
	task         parser.Task
	taskOffset   int
	depth        int
	block        int
	dragLine     int
	formula      string
	footnote     string
	alert        parser.Alert
	displayLabel string
}

func (m liveMarker) has(f liveMarkerFlags) bool { return m.flags&f != 0 }

func (m *liveMarker) set(f liveMarkerFlags) { m.flags |= f }

func (m *liveMarker) clear(f liveMarkerFlags) { m.flags &^= f }

func (m liveMarker) isList() bool {
	return m.flags&(markerOrdered|markerUnordered|markerTask) != 0
}

type liveListLine struct {
	contentStart  int
	markerStart   int
	tokenEnd      int
	markerEnd     int
	indentBytes   int
	indentCols    int
	contentIndent int
	ordered       bool
	marker        byte
	depth         int
	ordinal       int
	listBlock     int
	empty         bool
}

type liveSyntheticList struct {
	liveListLine
	parentIndent int
	canIndent    bool
	unindentNum  int
}

type liveSyntheticListShift struct {
	startNum   int
	sourceLine int
}

type liveListStackEntry struct {
	indentCols    int
	contentIndent int
	indentBytes   int
	depth         int
	ordinal       int
	ordered       bool
	marker        byte
	synthetic     bool
	sourceLine    int
}

type liveBlock struct {
	liveRange
	kind      parser.Kind
	text      string
	images    mdxmd.ImageBlock
	imageOnly bool
}

type liveLink struct {
	liveRange
	dest string
}

type liveFormatSpans struct {
	bold, italic, code, strike []liveFormatRange
}

type liveFormatRange struct {
	full    liveRange
	visible liveRange
}

type liveInlineSyntax struct {
	full    liveRange
	content liveRange
}

type liveCodeSpan struct {
	full  liveRange
	inner liveRange
}

type liveProjection struct {
	doc            *parser.Document
	version        uint64
	loaded         bool
	sourceLen      int
	sourceHash     [32]byte
	refDefs        string
	source         mdxmd.SourceIndex
	markers        []liveMarker
	markerExtras   []liveMarkerExtra
	orderedLists   []liveLines
	headings       []liveHeadingLine
	blocks         []liveBlock
	links          []liveLink
	fences         []liveRange
	quotes         []liveQuote
	quoteLines     []int
	quoteDepths    []int
	quoteGapLines  []int
	listIndents    []liveListIndent
	hiddenLines    []int
	defTermLines   []int
	fullLineHidden map[int]bool
	blankLines     []int
	contentLines   liveLines
	tables         [][]liveTableRow
	strikes        []liveRange
	codeSpans      []liveCodeSpan
	inlineSpans    []liveRange
	inlineSyntax   []liveInlineSyntax
	formats        liveFormatSpans
	hidden         []liveRange
	hiddenPrefix   []int
	hiddenReady    bool
}

type liveHeadingLine struct {
	line, level, textStart int
}

type liveQuoteLine struct {
	depth    int
	interior bool
}

type liveTableCell struct {
	liveRange
	displayEnd int
	inlines    []parser.Inline
	align      parser.Align
	empty      bool
}

func (c liveTableCell) caretEnd() int {
	if c.empty {
		return c.start
	}
	return c.end
}

type liveTableRow struct {
	liveRange
	header bool
	cells  []liveTableCell
}

func (p *liveProjection) extraOf(m liveMarker) *liveMarkerExtra {
	if m.extra <= 0 {
		return nil
	}
	return &p.markerExtras[m.extra-1]
}

func (p *liveProjection) ensureExtra(m *liveMarker) *liveMarkerExtra {
	if m.extra <= 0 {
		p.markerExtras = append(p.markerExtras, liveMarkerExtra{})
		m.extra = int32(len(p.markerExtras))
	}
	return &p.markerExtras[m.extra-1]
}

func (p *liveProjection) marker(start, end int, text string) *liveMarker {
	if start >= end {
		return nil
	}
	m := liveMarker{Start: start, End: end}
	if text != "" {
		p.markerExtras = append(p.markerExtras, liveMarkerExtra{text: text})
		m.extra = int32(len(p.markerExtras))
		m.flags |= markerHasText
	}
	p.markers = append(p.markers, m)
	return &p.markers[len(p.markers)-1]
}

// releaseDoc 释放 AST 与行索引，保留已提取的轻量投影数据
func (p *liveProjection) releaseDoc() {
	p.doc = nil
	p.source = mdxmd.SourceIndex{}
}

// acquireDoc 为低频列表缩进与重排按需构建临时 AST，使用后由调用方释放
func (p *liveProjection) acquireDoc(snap editor.Snapshot) (*parser.Document, func()) {
	if p.doc != nil && p.loaded && p.version == snap.Version() {
		prevSource := p.source
		p.source.Reset(p.doc.Source())
		return p.doc, func() {
			p.source = prevSource
		}
	}
	d := parser.New(mdxmd.PreviewExtensions)
	src := snap.String()
	d.Set(src)
	prevDoc, prevSource := p.doc, p.source
	p.doc = d
	p.source.Reset(d.Source())
	return d, func() {
		p.doc = prevDoc
		p.source = prevSource
	}
}

func (p *liveProjection) read(snap editor.Snapshot) {
	if p.loaded && (p.version == snap.Version() || p.matchesSnapshot(snap)) {
		p.version = snap.Version()
		return
	}
	initialLoad := !p.loaded
	p.loaded, p.version = true, snap.Version()
	p.hiddenReady = false
	if p.doc == nil {
		p.doc = parser.New(mdxmd.PreviewExtensions)
	}
	d := p.doc
	src := snap.String()
	p.sourceLen = len(src)
	p.sourceHash = sha256.Sum256([]byte(src))
	d.Set(src)
	src = d.Source()
	p.source.Reset(src)
	syntheticLists, syntheticShifts := p.findSyntheticLists(snap)
	p.markers = p.markers[:0]
	clear(p.markerExtras)
	p.markerExtras = p.markerExtras[:0]
	p.orderedLists = p.orderedLists[:0]
	p.headings = p.headings[:0]
	p.blocks = p.blocks[:0]
	p.links = p.links[:0]
	p.fences = p.fences[:0]
	p.quotes = p.quotes[:0]
	p.quoteLines = p.quoteLines[:0]
	p.quoteDepths = p.quoteDepths[:0]
	p.quoteGapLines = p.quoteGapLines[:0]
	p.listIndents = p.listIndents[:0]
	p.hiddenLines = p.hiddenLines[:0]
	p.defTermLines = p.defTermLines[:0]
	if p.fullLineHidden != nil {
		clear(p.fullLineHidden)
	}
	p.blankLines = p.blankLines[:0]
	p.tables = p.tables[:0]
	p.strikes = p.strikes[:0]
	p.codeSpans = p.codeSpans[:0]
	p.inlineSpans = p.inlineSpans[:0]
	p.inlineSyntax = p.inlineSyntax[:0]
	p.formats.bold = p.formats.bold[:0]
	p.formats.italic = p.formats.italic[:0]
	p.formats.code = p.formats.code[:0]
	p.formats.strike = p.formats.strike[:0]
	p.refDefs = ""
	p.contentLines = liveLines{first: snap.LineCount(), last: -1}
	for line, text := range p.source.Lines {
		if strings.TrimSpace(text) == "" {
			p.blankLines = append(p.blankLines, line)
		} else {
			p.contentLines.first = min(p.contentLines.first, line)
			p.contentLines.last = line
		}
	}
	var noteNumbers map[string]int
	if strings.Contains(src, "[^") {
		noteNumbers = indexFootnoteNumbers(d)
	}
	linkIntern := map[string]string{}
	ordinals := map[int]int{}
	coveredUntil := 0
	spans := mdxmd.PreviewBoldCodeMarkers(src, d)
	for i := 0; i < len(spans); i += 2 {
		if mark := p.marker(spans[i].Start, spans[i].End, ""); mark != nil {
			mark.set(markerInline)
		}
		if i+1 >= len(spans) {
			continue
		}
		if mark := p.marker(spans[i+1].Start, spans[i+1].End, ""); mark != nil {
			mark.set(markerInline)
		}
	}
	quoteLines := map[int]liveQuoteLine{}
	var coveredLines []bool
	if strings.Contains(src, "]:") {
		coveredLines = make([]bool, snap.LineCount())
	}
	markCovered := func(first, last int) {
		for ln := max(0, first); ln <= min(last, len(coveredLines)-1); ln++ {
			coveredLines[ln] = true
		}
	}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind == parser.List && b.Ordered && b.Start < b.End {
			p.orderedLists = append(p.orderedLists, liveLines{
				first: p.source.LineOf(b.Start),
				last:  p.source.LineOf(max(b.Start, b.End-1)),
			})
		}
		if len(coveredLines) > 0 && b.Start < b.End && b.Parent == 0 {
			markCovered(p.source.LineOf(b.Start), p.source.LineOf(max(b.Start, b.End-1)))
		}
		if b.Start < coveredUntil || b.Start >= b.End && b.Kind != parser.Quote && b.Kind != parser.Heading {
			continue
		}
		line := p.source.LineOf(b.Start)
		switch b.Kind {
		case parser.Heading:
			lineStart := snap.LineStart(line)
			lineEnd := snap.LineEnd(line)
			prefix := liveHeadingPrefix(snap.Slice(b.Start, lineEnd))
			if prefix > 0 {
				heading := liveHeadingLine{line: line, level: b.Level}
				prefixStart := headingPrefixStart(snap, line, b.Start)
				in := d.Inlines(i)
				prefixEnd := b.Start + prefix
				if len(in) > 0 {
					prefixEnd = in[0].Start
					tailStart := in[0].End
					for _, node := range in[1:] {
						if node.End > tailStart {
							tailStart = node.End
						}
					}
					if tailEnd := snap.LineEnd(p.source.LineOf(b.End)); tailStart < tailEnd && strings.Contains(snap.Slice(tailStart, tailEnd), "#") {
						p.marker(tailStart, tailEnd, "")
					}
				}
				heading.textStart = prefixEnd - lineStart
				if mark := p.marker(prefixStart, prefixEnd, ""); mark != nil {
					mark.set(markerCaretAfter)
				}
				p.headings = append(p.headings, heading)
			} else if !mdxmd.IsSingleDashSetextHeading(src, b) {
				lastLine := p.source.LineOf(max(b.Start, b.End-1))
				underlineLine := lastLine
				if !isSetextUnderline(snap.Line(underlineLine)) && lastLine+1 < snap.LineCount() && isSetextUnderline(snap.Line(lastLine+1)) {
					underlineLine = lastLine + 1
				}
				if underlineLine <= line || !isSetextUnderline(snap.Line(underlineLine)) {
					continue
				}
				if _, synthetic := syntheticLists[underlineLine]; !synthetic {
					for ln := line; ln < underlineLine; ln++ {
						p.headings = append(p.headings, liveHeadingLine{line: ln, level: b.Level})
					}
					p.hiddenLines = append(p.hiddenLines, underlineLine)
				}
			}
		case parser.Item:
			if !listItemRenderable(d, snap, i) {
				continue
			}
			list := d.Block(b.Parent)
			mark := "• "
			end := b.Start + 1
			if list.Ordered {
				for end < b.End && src[end] != '.' && src[end] != ')' {
					end++
				}
				end++
				startNum := list.Number
				if shift, ok := syntheticShifts[b.Parent]; ok {
					startNum = shift.startNum
				}
				mark = orderedListLabel(startNum+ordinals[b.Parent], mdxmd.ListDepth(d, b.Parent), list.Marker)
				ordinals[b.Parent]++
			}
			if end >= b.End || src[end] != ' ' && src[end] != '\t' {
				continue
			}
			for end < b.End && (src[end] == ' ' || src[end] == '\t') {
				end++
			}
			task := parser.NoTask
			taskOffset := -1
			if b.Task != parser.NoTask && end+3 <= b.End && src[end] == '[' && src[end+2] == ']' {
				task = b.Task
				taskOffset = end + 1
				end += 3
				for end < b.End && (src[end] == ' ' || src[end] == '\t') {
					end++
				}
			}
			depth := mdxmd.ListDepth(d, b.Parent)
			if depth > 0 {
				content := snap.LineStart(line)
				if prefix, _, quoted := nestedQuoteLineContent(snap.Line(line)); quoted {
					content += len(prefix)
				}
				if indent := p.marker(content, b.Start, ""); indent != nil {
					indent.set(markerCaretAfter)
				}
				p.listIndents = append(p.listIndents, liveListIndent{line: line, depth: depth})
			}
			replacement := p.marker(b.Start, min(end, b.End), mark)
			if replacement != nil {
				replacement.set(markerCaretAfter)
				if list.Ordered {
					replacement.set(markerOrdered)
				} else if task == parser.NoTask {
					replacement.set(markerUnordered)
				}
				ex := p.ensureExtra(replacement)
				ex.task = task
				ex.taskOffset = taskOffset
				ex.depth = depth
				ex.block = i
				ex.dragLine = line
				ex.displayLabel = strings.TrimSpace(mark)
				if task != parser.NoTask {
					replacement.set(markerTask)
					replacement.clear(markerUnordered)
					ex.displayLabel = "任务"
				}
			}
		case parser.Quote:
			p.collectQuote(snap, d, i, b.Start, b.End, quoteLines, syntheticLists)
		case parser.Table:
			p.table(snap, i)
			i = b.Next - 1
			continue
		case parser.FootnoteDefinition:
			if lineEnd := snap.LineEnd(line); b.Start < lineEnd {
				head := snap.Slice(b.Start, lineEnd)
				if colon := strings.Index(head, "]:"); colon >= 0 {
					end := b.Start + colon + 2
					for end < lineEnd && (src[end] == ' ' || src[end] == '\t') {
						end++
					}
					label := b.Label()
					if note := noteNumbers[parser.NormalizeLabel(label)]; note > 0 {
						label = strconv.Itoa(note)
					}
					if mark := p.marker(b.Start, end, "["+label+"] "); mark != nil {
						mark.set(markerCaretAfter | markerHasFootnote)
						p.ensureExtra(mark).footnote = "[" + label + "]"
					}
				}
			}
			continue
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock, parser.Frontmatter, parser.ThematicBreak:
			if b.Kind == parser.CodeBlock {
				if !liveCodeBlockReady(snap, b) {
					continue
				}
				p.fences = append(p.fences, liveRange{b.Start, snap.LineEnd(p.source.LineOf(b.End)) + 1})
				firstLine := p.source.LineOf(b.Start)
				lastLine := p.source.LineOf(max(b.Start, b.End-1))
				firstText := snap.Slice(b.Start, snap.LineEnd(firstLine))
				if _, content, quoted := nestedQuoteLineContent(firstText); quoted {
					firstText = content
				}
				if ch, fence, fenced := openingCodeFence(firstText); fenced {
					p.markFullLineHidden(firstLine)
					closeText := snap.Line(lastLine)
					if _, content, quoted := nestedQuoteLineContent(closeText); quoted {
						closeText = content
					}
					if lastLine > firstLine && codeFence(closeText, ch, fence, true) {
						p.markFullLineHidden(lastLine)
					}
				}
			}
			images, imageBlock := mdxmd.ExtractImageBlock(d, i)
			if b.Kind != parser.HTMLBlock || imageBlock || supportedLiveHTML(d.Lines(i)) {
				end := snap.LineEnd(p.source.LineOf(b.End))
				if b.Kind == parser.HTMLBlock {
					if n, ok := mdxmd.HTMLContainerEnd(src[b.Start:]); ok {
						end = snap.LineEnd(p.source.LineOf(b.Start + n))
						coveredUntil = end
					}
				}
				if b.Kind != parser.CodeBlock {
					firstLine := p.source.LineOf(b.Start)
					lastLine := p.source.LineOf(max(b.Start, end))
					for ln := firstLine; ln <= lastLine; ln++ {
						p.markFullLineHidden(ln)
					}
				}
				p.blocks = append(p.blocks, liveBlock{
					liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end],
					images: images, imageOnly: imageBlock,
				})
				i = b.Next - 1
			}
			continue
		}
		if b.Kind != parser.Heading && b.Kind != parser.Paragraph {
			continue
		}
		if b.Kind == parser.Paragraph {
			if images, ok := mdxmd.ExtractImageBlock(d, i); ok {
				end := snap.LineEnd(p.source.LineOf(b.End))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end], images: images, imageOnly: true})
				continue
			}
			if images, imageEnd, ok := mdxmd.ExtractLeadingImageBlock(d, i); ok {
				end := snap.LineEnd(p.source.LineOf(max(imageEnd-1, b.Start)))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end], images: images})
				p.inline(snap, d.Inlines(i), noteNumbers, linkIntern, end)
				continue
			}
			if needsLiveRichHTMLBlock(d, i) {
				end := snap.LineEnd(p.source.LineOf(b.End))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end]})
				continue
			}
			p.detectDefinitionList(snap, b, line)
		}
		p.inline(snap, d.Inlines(i), noteNumbers, linkIntern, 0)
	}
	if len(syntheticLists) != 0 {
		p.addSyntheticLists(snap, syntheticLists)
	}
	p.finalizeQuotes(snap, quoteLines)
	if len(coveredLines) > 0 {
		p.collectLinkRefDefLines(snap, coveredLines)
	}
	sort.Ints(p.hiddenLines)
	sort.SliceStable(p.quotes, func(i, j int) bool {
		if p.quotes[i].last == p.quotes[j].last {
			return p.quotes[i].first < p.quotes[j].first
		}
		return p.quotes[i].last < p.quotes[j].last
	})
	p.dropBlankLinesInFences(snap)
	if len(p.blocks) > 0 {
		p.refDefs = mdxmd.ExtractLinkRefDefs(src)
	}
	// 行索引仅在投影构建阶段使用，始终及时释放；初次只读加载后也立即释放整棵 AST
	p.source = mdxmd.SourceIndex{}
	if initialLoad {
		p.doc = nil
	}
}

func (p *liveProjection) matchesSnapshot(snap editor.Snapshot) bool {
	if snap.Len() != p.sourceLen {
		return false
	}
	h := sha256.New()
	var buf [1024]byte
	snap.Chunks(0, snap.Len(), func(chunk string) bool {
		for len(chunk) > 0 {
			n := copy(buf[:], chunk)
			_, _ = h.Write(buf[:n])
			chunk = chunk[n:]
		}
		return true
	})
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum == p.sourceHash
}

// buildHidden records hidden inline markers so format spans and
// selections can be compared by their visible text.
func (p *liveProjection) buildHidden() {
	if p.hiddenReady {
		return
	}
	p.hiddenReady = true
	p.hidden = p.hidden[:0]
	for _, mark := range p.markers {
		if !mark.has(markerInline) || mark.has(markerHasText) || mark.Start >= mark.End {
			continue
		}
		p.hidden = append(p.hidden, liveRange{mark.Start, mark.End})
	}
	sort.Slice(p.hidden, func(i, j int) bool {
		if p.hidden[i].start == p.hidden[j].start {
			return p.hidden[i].end < p.hidden[j].end
		}
		return p.hidden[i].start < p.hidden[j].start
	})
	out := p.hidden[:0]
	for _, r := range p.hidden {
		if n := len(out); n > 0 && r.start <= out[n-1].end {
			out[n-1].end = max(out[n-1].end, r.end)
			continue
		}
		out = append(out, r)
	}
	p.hidden = out
	p.hiddenPrefix = p.hiddenPrefix[:0]
	p.hiddenPrefix = append(p.hiddenPrefix, 0)
	for _, r := range p.hidden {
		p.hiddenPrefix = append(p.hiddenPrefix, p.hiddenPrefix[len(p.hiddenPrefix)-1]+r.end-r.start)
	}
	for _, spans := range [][]liveFormatRange{p.formats.bold, p.formats.italic, p.formats.code, p.formats.strike} {
		for i := range spans {
			spans[i].visible = liveRange{p.visibleOffset(spans[i].full.start), p.visibleOffset(spans[i].full.end)}
		}
	}
}

// visibleOffset maps a source offset to the offset of the visible text
// before it, collapsing hidden inline markers.
func (p *liveProjection) visibleOffset(at int) int {
	p.buildHidden()
	i := sort.Search(len(p.hidden), func(i int) bool { return p.hidden[i].end > at })
	if i < len(p.hidden) && p.hidden[i].start < at {
		return p.hidden[i].start - p.hiddenPrefix[i]
	}
	return at - p.hiddenPrefix[i]
}

// visibleSourceRange trims hidden inline markers at the edges of a
// selection so wrapping keeps them outside the new markers.
func (p *liveProjection) visibleSourceRange(start, end int) (int, int) {
	p.buildHidden()
	for {
		i := sort.Search(len(p.hidden), func(i int) bool { return p.hidden[i].end > start })
		if i == len(p.hidden) || p.hidden[i].start > start {
			break
		}
		start = p.hidden[i].end
	}
	for {
		i := sort.Search(len(p.hidden), func(i int) bool { return p.hidden[i].start >= end })
		if i == 0 || end > p.hidden[i-1].end {
			break
		}
		end = p.hidden[i-1].start
	}
	return start, end
}

func (p *liveProjection) dropBlankLinesInFences(snap editor.Snapshot) {
	out := p.blankLines[:0]
	for _, line := range p.blankLines {
		if _, inFence := p.codeAtLine(snap, line); !inFence {
			out = append(out, line)
		}
	}
	p.blankLines = out
}

func (p *liveProjection) codeAtLine(snap editor.Snapshot, line int) (liveLines, bool) {
	at := snap.LineStart(line)
	i := sort.Search(len(p.fences), func(i int) bool { return p.fences[i].end > at })
	if i < len(p.fences) {
		fence := p.fences[i]
		first := snap.LineOf(fence.start)
		if first <= line {
			return liveLines{first, snap.LineOf(fence.end - 1)}, true
		}
	}
	return liveLines{}, false
}

func (p *liveProjection) quoteAt(line int) (liveQuote, bool) {
	i := sort.Search(len(p.quotes), func(i int) bool { return p.quotes[i].last >= line })
	var found liveQuote
	ok := false
	for ; i < len(p.quotes); i++ {
		quote := p.quotes[i]
		if !quote.contains(line) {
			continue
		}
		if !ok || quote.depth > found.depth {
			found, ok = quote, true
		}
	}
	return found, ok
}

func (p *liveProjection) collectQuote(snap editor.Snapshot, d *parser.Document, blockIdx, start, end int, quoteLines map[int]liveQuoteLine, syntheticLists map[int]liveSyntheticList) {
	depth := quoteBlockDepth(d, blockIdx)
	first, last := snap.LineOf(start), snap.LineOf(max(start, end-1))
	if depth == 1 {
		// A quote starts only after whitespace follows its marker. Once started,
		// bare markers can still separate paragraphs inside the quote.
		for first <= last {
			lineStart := max(start, snap.LineStart(first))
			prefix, _, _, ok := quoteLinePrefix(snap.Slice(lineStart, snap.LineEnd(first)))
			if ok && prefix[len(prefix)-1] != '>' {
				start = lineStart
				break
			}
			first++
		}
		if first > last {
			return
		}
		// The parser's source range can stop before trailing empty quote lines or Setext-like empty list markers.
		for last+1 < snap.LineCount() {
			_, content, ok := quoteLineContent(snap.Line(last + 1))
			if !ok {
				break
			}
			_, synthetic := syntheticLists[last+1]
			if strings.TrimSpace(content) != "" && !synthetic {
				break
			}
			last++
		}
	}
	alert := d.Block(blockIdx).Alert
	p.quotes = append(p.quotes, liveQuote{liveLines: liveLines{first, last}, depth: depth, alert: alert})
	if alert != parser.NoAlert {
		prefix, _, _, _ := quoteLinePrefix(snap.Line(first))
		if mark := p.marker(snap.LineStart(first)+len(prefix), snap.LineEnd(first), alert.String()); mark != nil {
			mark.set(markerHasAlert)
			p.ensureExtra(mark).alert = alert
		}
	}
	for line := first; line <= last; line++ {
		if depth > quoteLines[line].depth {
			quoteLines[line] = liveQuoteLine{depth: depth, interior: first < line && line < last}
		}
	}
}

func (p *liveProjection) finalizeQuotes(snap editor.Snapshot, quoteLines map[int]liveQuoteLine) {
	if len(quoteLines) == 0 {
		return
	}
	lines := make([]int, 0, len(quoteLines))
	for line := range quoteLines {
		lines = append(lines, line)
	}
	sort.Ints(lines)
	for _, line := range lines {
		quote := quoteLines[line]
		p.quoteLines = append(p.quoteLines, line)
		p.quoteDepths = append(p.quoteDepths, quote.depth)
		if p.fullLineHidden[line] {
			continue
		}
		lineStart := snap.LineStart(line)
		lineText := snap.Line(line)
		prefix, depth, content, ok := quoteLinePrefixLimit(lineText, quote.depth)
		if ok {
			if quote.interior && depth == quote.depth && strings.Trim(content, " \t") == "" {
				p.quoteGapLines = append(p.quoteGapLines, line)
			}
			if mark := p.marker(lineStart, lineStart+len(prefix), ""); mark != nil {
				mark.set(markerCaretAfter)
			}
		}
	}
}

func isSetextUnderline(line string) bool {
	if _, content, quoted := quoteLineContent(line); quoted {
		line = content
	}
	trimmed := strings.TrimSpace(line)
	if len(trimmed) == 0 {
		return false
	}
	ch := trimmed[0]
	if ch != '=' && ch != '-' {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return false
		}
	}
	return true
}

func needsLiveRichHTMLBlock(d *parser.Document, blockIdx int) bool {
	b := d.Block(blockIdx)
	if b.Parent > 0 && d.Block(b.Parent).Kind == parser.Item {
		return false
	}
	for _, in := range d.Inlines(blockIdx) {
		if in.Kind != parser.HTML {
			continue
		}
		if _, ok := mdxmd.ParseSpanOpenTag(in.Text); ok {
			return true
		}
		if _, ok := mdxmd.ParseAnchorOpenTag(in.Text); ok {
			return true
		}
	}
	return false
}

func (p *liveProjection) collectLinkRefDefLines(snap editor.Snapshot, covered []bool) {
	n := snap.LineCount()
	for line := 0; line < n; {
		if covered[line] {
			line++
			continue
		}
		trimmed := strings.TrimLeft(snap.Line(line), " \t")
		if trimmed == "" || trimmed[0] != '[' || !strings.Contains(trimmed, "]:") {
			line++
			continue
		}
		for line < n && !covered[line] && strings.TrimSpace(snap.Line(line)) != "" {
			p.hiddenLines = append(p.hiddenLines, line)
			line++
		}
	}
}

func (p *liveProjection) detectDefinitionList(snap editor.Snapshot, b *parser.Block, first int) {
	last := p.source.LineOf(max(b.Start, b.End-1))
	if last <= first {
		return
	}
	if strings.HasPrefix(strings.TrimLeft(snap.Line(first), " \t"), ": ") {
		return
	}
	for line := first + 1; line <= last; line++ {
		text := snap.Line(line)
		trimmed := strings.TrimLeft(text, " \t")
		if !(strings.HasPrefix(trimmed, ": ") || strings.HasPrefix(trimmed, ":\t")) {
			return
		}
	}
	p.defTermLines = append(p.defTermLines, first)
	for line := first + 1; line <= last; line++ {
		text := snap.Line(line)
		i := 0
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i < len(text) && text[i] == ':' {
			i++
			for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
				i++
			}
			lineStart := snap.LineStart(line)
			if mark := p.marker(lineStart, lineStart+i, ""); mark != nil {
				mark.set(markerCaretAfter | markerDefinition)
			}
		}
	}
}

func (p *liveProjection) inline(snap editor.Snapshot, in []parser.Inline, notes map[string]int, linkIntern map[string]string, from int) {
	p.collectFormats(in, from)
	p.collectInlineSyntax(p.doc.Source(), in, from)
	src := p.doc.Source()
	for i, node := range in {
		if node.Start >= node.End || node.End <= from {
			continue
		}
		switch node.Kind {
		case parser.Text:
			p.escapeMarkers(node)
			p.entityMarkers(node)
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Link:
			if node.Kind == parser.Link && node.Dest != "" && !node.Pending {
				dest := node.Dest
				if cached, ok := linkIntern[dest]; ok {
					dest = cached
				} else {
					dest = strings.Clone(dest)
					linkIntern[dest] = dest
				}
				p.links = append(p.links, liveLink{liveRange{node.Start, node.End}, dest})
			}
			if i+1 < node.Next {
				childEnd := in[i+1].End
				for k := i + 2; k < node.Next; k++ {
					if in[k].End > childEnd {
						childEnd = in[k].End
					}
				}
				inner := liveRange{in[i+1].Start, childEnd}
				if inner.start < inner.end {
					p.inlineSpans = append(p.inlineSpans, inner)
				}
				if mark := p.marker(node.Start, in[i+1].Start, ""); mark != nil {
					mark.set(markerInline)
				}
				if mark := p.marker(childEnd, node.End, ""); mark != nil {
					mark.set(markerInline | markerClickAfter)
				}
				if node.Kind == parser.Strikethrough {
					p.strikes = append(p.strikes, inner)
				}
			} else if node.Auto && src[node.Start] == '<' {
				if node.Start+1 < node.End-1 {
					p.inlineSpans = append(p.inlineSpans, liveRange{node.Start + 1, node.End - 1})
				}
				if mark := p.marker(node.Start, node.Start+1, ""); mark != nil {
					mark.set(markerInline)
				}
				if mark := p.marker(node.End-1, node.End, ""); mark != nil {
					mark.set(markerInline | markerClickAfter)
				}
			}
		case parser.Code:
			n := 0
			for node.Start+n < node.End && src[node.Start+n] == '`' {
				n++
			}
			innerStart, innerEnd := node.Start+n, node.End-n
			if innerEnd-innerStart >= 2 && src[innerStart] == ' ' && src[innerEnd-1] == ' ' &&
				strings.Trim(src[innerStart:innerEnd], " ") != "" {
				innerStart++
				innerEnd--
			}
			if innerStart < innerEnd {
				inner := liveRange{innerStart, innerEnd}
				p.codeSpans = append(p.codeSpans, liveCodeSpan{
					full:  liveRange{node.Start, node.End},
					inner: inner,
				})
				p.inlineSpans = append(p.inlineSpans, inner)
			}
			if mark := p.marker(node.Start, innerStart, ""); mark != nil {
				mark.set(markerInline | markerCode)
				if before, _ := utf8.DecodeLastRuneInString(src[:node.Start]); node.Start > 0 && innerStart < innerEnd {
					if !unicode.IsSpace(before) {
						mark.set(markerSpace)
					}
				}
			}
			if mark := p.marker(innerEnd, node.End, ""); mark != nil {
				mark.set(markerInline | markerCode | markerClickAfter)
				if innerStart < innerEnd {
					if node.End >= len(src) {
						mark.set(markerSpace)
					} else if after, _ := utf8.DecodeRuneInString(src[node.End:]); after == '\n' || after == '\r' || !unicode.IsSpace(after) {
						mark.set(markerSpace)
					}
				}
			}
		case parser.FootnoteRef:
			if ord := notes[parser.NormalizeLabel(node.Text)]; ord > 0 {
				if mark := p.marker(node.Start, node.End, "["+strconv.Itoa(ord)+"]"); mark != nil {
					mark.set(markerInline)
				}
			}
		case parser.Image:
			if strings.TrimSpace(node.Dest) == "" {
				continue
			}
			if mark := p.marker(node.Start, node.End, parser.PlainText(in[i+1:node.Next])); mark != nil {
				mark.set(markerInline | markerImage)
			}
		case parser.Math:
			if liveEscapedMath(src, node) {
				p.escapeAt(node.Start)
				p.escapeAt(node.End - 2)
				continue
			}
			if !node.Display && snap.LineOf(node.Start) == snap.LineOf(node.End) {
				if mark := p.marker(node.Start, node.End, node.Text); mark != nil {
					mark.set(markerInline | markerHasFormula)
					p.ensureExtra(mark).formula = node.Text
				}
			}
		case parser.HTML:
			if liveInlineTag(node.Text) {
				if mark := p.marker(node.Start, node.End, ""); mark != nil {
					mark.set(markerInline)
					if strings.HasPrefix(node.Text, "</") {
						mark.set(markerClickAfter)
					}
				}
			}
		}
	}
}

func (p *liveProjection) collectInlineSyntax(src string, in []parser.Inline, from int) {
	for _, node := range in {
		if node.End <= from {
			continue
		}
		switch node.Kind {
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Code, parser.Link:
			p.addInlineSyntax(src, node)
		}
	}
}

func (p *liveProjection) addInlineSyntax(src string, node parser.Inline) {
	if node.Start < 0 || node.End > len(src) || node.Start >= node.End {
		return
	}
	var open, close int
	switch node.Kind {
	case parser.Strong:
		open, close = liveDelimiterEdges(src, node.Start, node.End, 2)
	case parser.Emphasis:
		open, close = liveDelimiterEdges(src, node.Start, node.End, 1)
	case parser.Strikethrough:
		open, close = liveDelimiterEdges(src, node.Start, node.End, 2)
	case parser.Code:
		open, close = liveDelimiterEdges(src, node.Start, node.End, node.End-node.Start)
		if open > 0 && close > 0 {
			innerStart, innerEnd := node.Start+open, node.End-close
			if innerEnd-innerStart >= 2 && src[innerStart] == ' ' && src[innerEnd-1] == ' ' &&
				strings.Trim(src[innerStart:innerEnd], " ") != "" {
				open++
				close++
			}
		}
	case parser.Link:
		if node.Auto {
			if src[node.Start] != '<' || src[node.End-1] != '>' {
				return
			}
			open, close = 1, 1
		} else {
			contentEnd := liveLinkContentEnd(src, node)
			open, close = 1, node.End-contentEnd
		}
	default:
		return
	}
	if open <= 0 || close <= 0 || node.Start+open >= node.End-close {
		return
	}
	p.inlineSyntax = append(p.inlineSyntax, liveInlineSyntax{
		full:    liveRange{node.Start, node.End},
		content: liveRange{node.Start + open, node.End - close},
	})
}

func liveDelimiterEdges(src string, start, end, limit int) (int, int) {
	if start < 0 || end > len(src) || start >= end || limit <= 0 {
		return 0, 0
	}
	ch := src[start]
	open := 0
	for start+open < end && open < limit && src[start+open] == ch {
		open++
	}
	close := 0
	for end-close-1 >= start && close < open && src[end-close-1] == ch {
		close++
	}
	if open == 0 || close == 0 {
		return 0, 0
	}
	return open, close
}

func liveLinkContentEnd(src string, node parser.Inline) int {
	depth := 0
	for i := node.Start + 1; i < node.End; i++ {
		switch src[i] {
		case '\\':
			i++
		case '`':
			n := 0
			for i+n < node.End && src[i+n] == '`' {
				n++
			}
			j := i + n
			for j < node.End {
				if src[j] != '`' {
					j++
					continue
				}
				m := 0
				for j+m < node.End && src[j+m] == '`' {
					m++
				}
				if m == n {
					i = j + m - 1
					break
				}
				j += m
			}
		case '[':
			depth++
		case ']':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return node.End
}

// collectFormats records the source spans of inline formats so the
// selection toolbar can show which ones cover the selected text.
func (p *liveProjection) collectFormats(in []parser.Inline, from int) {
	for _, node := range in {
		if node.Start >= node.End || node.End <= from {
			continue
		}
		span := liveRange{node.Start, node.End}
		switch node.Kind {
		case parser.Strong:
			p.formats.bold = append(p.formats.bold, liveFormatRange{full: span})
		case parser.Emphasis:
			p.formats.italic = append(p.formats.italic, liveFormatRange{full: span})
		case parser.Code:
			p.formats.code = append(p.formats.code, liveFormatRange{full: span})
		case parser.Strikethrough:
			p.formats.strike = append(p.formats.strike, liveFormatRange{full: span})
		}
	}
}

// escapeMarkers hides the backslash of a CommonMark escape in rendered text.
func (p *liveProjection) escapeMarkers(node parser.Inline) {
	src := p.doc.Source()
	for i := node.Start; i+1 < node.End; i++ {
		if src[i] != '\\' || !liveEscapable(src[i+1]) {
			continue
		}
		p.escapeAt(i)
		i++
	}
}

func (p *liveProjection) escapeAt(at int) {
	if mark := p.marker(at, at+1, ""); mark != nil {
		mark.set(markerInline)
	}
}

// entityMarkers decodes CommonMark HTML character references in rendered text.
func (p *liveProjection) entityMarkers(node parser.Inline) {
	src := p.doc.Source()
	for i := node.Start; i < node.End; i++ {
		if src[i] == '\\' && i+1 < node.End && liveEscapable(src[i+1]) {
			i++
			continue
		}
		if src[i] != '&' {
			continue
		}
		limit := min(node.End, i+36)
		semi := -1
		for j := i + 1; j < limit; j++ {
			c := src[j]
			if c == ';' {
				semi = j
				break
			}
			if c == '&' || c == ' ' || c == '\t' || c == '\n' || c == '<' {
				break
			}
		}
		if semi <= i+1 {
			continue
		}
		raw := src[i : semi+1]
		if decoded := html.UnescapeString(raw); decoded != raw {
			if mark := p.marker(i, semi+1, decoded); mark != nil {
				mark.set(markerInline)
			}
			i = semi
		}
	}
}

func headingPrefixStart(snap editor.Snapshot, line, blockStart int) int {
	minStart := snap.LineStart(line)
	if prefix, _, quoted := nestedQuoteLineContent(snap.Line(line)); quoted {
		minStart += len(prefix)
	}
	if blockStart <= minStart || blockStart-minStart > 3 {
		return blockStart
	}
	for _, b := range snap.Slice(minStart, blockStart) {
		if b != ' ' {
			return blockStart
		}
	}
	return minStart
}

func liveHeadingPrefix(line string) int {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	start := i
	for i < len(line) && line[i] == '#' && i-start < 6 {
		i++
	}
	if i == start || i >= len(line) || line[i] != ' ' && line[i] != '\t' {
		return 0
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}

func liveEscapable(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// liveEscapedMath tells a bracket or paren pair the parser read as math
// that is really CommonMark's escaped delimiters around prose.
// ASCII bodies stay math, since \(x\) is how inline TeX is written.
func liveEscapedMath(src string, node parser.Inline) bool {
	if node.End-node.Start < 4 {
		return false
	}
	open := src[node.Start+1]
	close := src[node.End-1]
	if src[node.Start] != '\\' || src[node.End-2] != '\\' ||
		open != '[' && open != '(' ||
		open == '[' && close != ']' || open == '(' && close != ')' {
		return false
	}
	for i := node.Start + 2; i < node.End-2; i++ {
		if src[i] >= 0x80 {
			return true
		}
	}
	return false
}

func quoteBlockDepth(d *parser.Document, block int) int {
	depth := 1
	for parent := d.Block(block).Parent; parent > 0; parent = d.Block(parent).Parent {
		if d.Block(parent).Kind == parser.Quote {
			depth++
		}
	}
	return depth
}

func liveColumns(s string) int {
	col := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\t' {
			col += 4 - col%4
		} else {
			col++
		}
	}
	return col
}

func liveLineIndentCols(text string, contentRel int) int {
	rel := contentRel + leadingIndentLen(text[contentRel:])
	return liveColumns(text[:rel]) - liveColumns(text[:contentRel])
}

// parseListMarkerLine reads a list marker at the line's content start,
// including empty items the Markdown parser may absorb into a paragraph
// or mistake for a Setext heading underline.
func mayStartList(text string) bool {
	text = strings.TrimLeft(text, " \t")
	if len(text) < 2 {
		return false
	}
	c := text[0]
	return c == '-' || c == '+' || c == '*' || c >= '0' && c <= '9'
}

func parseListMarkerLine(snap editor.Snapshot, line int) (liveListLine, bool) {
	text := snap.Line(line)
	lineStart := snap.LineStart(line)
	prefix, _, _, quoted := quoteLinePrefix(text)
	contentRel := 0
	if quoted {
		contentRel = len(prefix)
	}
	content := text[contentRel:]
	indentBytes := leadingIndentLen(content)
	rest := content[indentBytes:]
	if len(rest) < 2 {
		return liveListLine{}, false
	}
	markerRel := contentRel + indentBytes
	markerStart := lineStart + markerRel
	info := liveListLine{
		contentStart: lineStart + contentRel,
		markerStart:  markerStart,
		indentBytes:  indentBytes,
		indentCols:   liveColumns(text[:markerRel]) - liveColumns(text[:contentRel]),
	}
	switch {
	case (rest[0] == '-' || rest[0] == '+' || rest[0] == '*') && (rest[1] == ' ' || rest[1] == '\t'):
		info.marker = rest[0]
		info.tokenEnd = markerStart + 1
	case rest[0] >= '0' && rest[0] <= '9':
		i := 0
		for i < len(rest) && i < 9 && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		if i >= len(rest) || rest[i] != '.' && rest[i] != ')' ||
			i+1 >= len(rest) || rest[i+1] != ' ' && rest[i+1] != '\t' {
			return liveListLine{}, false
		}
		info.ordered = true
		info.marker = rest[i]
		info.tokenEnd = markerStart + i + 1
	default:
		return liveListLine{}, false
	}
	lineEnd := snap.LineEnd(line)
	info.markerEnd = info.tokenEnd
	for info.markerEnd < lineEnd && (snap.Slice(info.markerEnd, info.markerEnd+1) == " " || snap.Slice(info.markerEnd, info.markerEnd+1) == "\t") {
		info.markerEnd++
	}
	info.contentIndent = liveColumns(text[:info.markerEnd-lineStart]) - liveColumns(text[:contentRel])
	info.empty = strings.TrimSpace(snap.Slice(info.markerEnd, lineEnd)) == ""
	return info, true
}

func recognizedListLines(d *parser.Document, snap editor.Snapshot) map[int]liveListLine {
	lines := map[int]liveListLine{}
	ordinals := map[int]int{}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind != parser.Item || !listItemRenderable(d, snap, i) {
			continue
		}
		line := snap.LineOf(b.Start)
		info, ok := parseListMarkerLine(snap, line)
		if !ok || info.markerStart != b.Start || info.tokenEnd >= b.End {
			continue
		}
		listIdx := b.Parent
		list := d.Block(listIdx)
		if list.Kind != parser.List {
			continue
		}
		info.ordered = list.Ordered
		info.marker = list.Marker
		info.depth = mdxmd.ListDepth(d, listIdx)
		info.listBlock = listIdx
		if list.Ordered {
			info.ordinal = list.Number + ordinals[listIdx]
			ordinals[listIdx]++
		} else {
			info.ordinal = 1
		}
		lines[line] = info
	}
	return lines
}

func updateListStack(stack *[]liveListStackEntry, info liveListLine) {
	s := *stack
	for len(s) > 0 {
		top := s[len(s)-1]
		if info.depth > top.depth {
			break
		}
		if info.depth == top.depth {
			break
		}
		s = s[:len(s)-1]
	}
	entry := liveListStackEntry{
		indentCols:    info.indentCols,
		contentIndent: info.contentIndent,
		indentBytes:   info.indentBytes,
		depth:         info.depth,
		ordinal:       info.ordinal,
		ordered:       info.ordered,
		marker:        info.marker,
	}
	if len(s) > 0 && s[len(s)-1].depth == info.depth {
		s[len(s)-1] = entry
	} else {
		s = append(s, entry)
	}
	*stack = s
}

func (p *liveProjection) findSyntheticLists(snap editor.Snapshot) (map[int]liveSyntheticList, map[int]liveSyntheticListShift) {
	d := p.doc
	lineCount := snap.LineCount()
	recognized := recognizedListLines(d, snap)
	skip := make([]bool, lineCount)
	inItem := make([]bool, lineCount)
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock, parser.Frontmatter, parser.ThematicBreak:
			first := p.source.LineOf(b.Start)
			last := p.source.LineOf(max(b.Start, b.End-1))
			for ln := first; ln <= last && ln < lineCount; ln++ {
				skip[ln] = true
			}
		case parser.Item:
			if !listItemRenderable(d, snap, i) {
				continue
			}
			first := p.source.LineOf(b.Start)
			last := p.source.LineOf(max(b.Start, b.End-1))
			for ln := first; ln <= last && ln < lineCount; ln++ {
				inItem[ln] = true
			}
		}
	}
	var stack []liveListStackEntry
	quoteDepth := 0
	out := map[int]liveSyntheticList{}
	shifts := map[int]liveSyntheticListShift{}
	for line, text := range p.source.Lines {
		prefix, qd, _, quoted := quoteLinePrefix(text)
		if qd != quoteDepth {
			stack = stack[:0]
			quoteDepth = qd
		}
		contentRel := 0
		if quoted {
			contentRel = len(prefix)
		}
		if strings.TrimSpace(text[contentRel:]) == "" {
			continue
		}
		if info, ok := recognized[line]; ok {
			for len(stack) > 0 && stack[len(stack)-1].depth > info.depth {
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 && stack[len(stack)-1].synthetic {
				top := stack[len(stack)-1]
				if top.depth == info.depth && top.ordered && info.ordered && top.marker == info.marker {
					if _, exists := shifts[info.listBlock]; !exists {
						shifts[info.listBlock] = liveSyntheticListShift{startNum: top.ordinal + 1, sourceLine: top.sourceLine}
					}
				}
			}
			if shift, exists := shifts[info.listBlock]; exists {
				list := d.Block(info.listBlock)
				info.ordinal = shift.startNum + (info.ordinal - list.Number)
			}
			updateListStack(&stack, info)
			continue
		}
		if skip[line] {
			if len(stack) > 0 && !inItem[line] {
				top := stack[len(stack)-1]
				if liveLineIndentCols(text, contentRel) < top.contentIndent {
					stack = stack[:0]
				}
			}
			continue
		}
		if mayStartList(text[contentRel:]) {
			if info, ok := parseListMarkerLine(snap, line); ok {
				for len(stack) > 0 && info.indentCols < stack[len(stack)-1].indentCols {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 0 {
					top := stack[len(stack)-1]
					// 空列表项与紧随其后被 CommonMark 吸收的非空同级项均按合成列表延续
					if info.empty || top.synthetic {
						if info.indentCols == top.indentCols || (top.depth > 0 && info.indentCols > top.indentCols && info.indentCols < top.contentIndent) {
							info.depth = top.depth
							if top.ordered == info.ordered && (!info.ordered || top.marker == info.marker) {
								info.ordinal = top.ordinal + 1
							} else {
								info.ordinal = 1
							}
							parentIndent := 0
							if top.depth > 0 {
								for j := len(stack) - 2; j >= 0; j-- {
									if stack[j].depth == top.depth-1 {
										parentIndent = stack[j].indentBytes
										break
									}
								}
							}
							out[line] = liveSyntheticList{liveListLine: info, parentIndent: parentIndent, canIndent: true}
							top.ordinal = info.ordinal
							top.ordered = info.ordered
							top.marker = info.marker
							top.contentIndent = info.contentIndent
							top.indentBytes = info.indentBytes
							top.synthetic = true
							top.sourceLine = line
							stack[len(stack)-1] = top
							continue
						}
						if info.indentCols >= top.contentIndent {
							info.depth = top.depth + 1
							info.ordinal = 1
							unindentNum := 0
							if info.ordered {
								unindentNum = 1
								if top.ordered && top.marker == info.marker {
									unindentNum = top.ordinal + 1
								}
							}
							out[line] = liveSyntheticList{liveListLine: info, parentIndent: top.indentBytes, unindentNum: unindentNum}
							stack = append(stack, liveListStackEntry{
								indentCols:    info.indentCols,
								contentIndent: info.contentIndent,
								indentBytes:   info.indentBytes,
								depth:         info.depth,
								ordinal:       info.ordinal,
								ordered:       info.ordered,
								marker:        info.marker,
								synthetic:     true,
								sourceLine:    line,
							})
							continue
						}
					}
				}
				// 顶层空列表项仅在行首无前置缩进时立即渲染
				if info.empty && info.indentBytes == 0 {
					ordinal := 1
					allow := !info.ordered
					if info.ordered {
						if n, err := strconv.Atoi(snap.Slice(info.markerStart, info.tokenEnd-1)); err == nil && n == 1 {
							ordinal = n
							allow = true
						}
					}
					if allow {
						info.depth = 0
						info.ordinal = ordinal
						out[line] = liveSyntheticList{liveListLine: info}
						stack = append(stack[:0], liveListStackEntry{
							indentCols:    info.indentCols,
							contentIndent: info.contentIndent,
							indentBytes:   info.indentBytes,
							depth:         0,
							ordinal:       info.ordinal,
							ordered:       info.ordered,
							marker:        info.marker,
							synthetic:     true,
							sourceLine:    line,
						})
						continue
					}
				}
			}
		}
		if len(stack) > 0 {
			top := stack[len(stack)-1]
			if !inItem[line] && liveLineIndentCols(text, contentRel) < top.contentIndent {
				stack = stack[:0]
			}
		}
	}
	return out, shifts
}

func (p *liveProjection) addSyntheticLists(snap editor.Snapshot, lists map[int]liveSyntheticList) {
	for line := 0; line < snap.LineCount(); line++ {
		info, ok := lists[line]
		if !ok {
			continue
		}
		label := "• "
		if info.ordered {
			label = orderedListLabel(info.ordinal, info.depth, info.marker)
		}
		replacement := p.marker(info.markerStart, info.markerEnd, label)
		replacement.set(markerCaretAfter | markerSynthetic)
		if info.ordered {
			replacement.set(markerOrdered)
		} else {
			replacement.set(markerUnordered)
		}
		if info.canIndent {
			replacement.set(markerCanIndent)
		}
		ex := p.ensureExtra(replacement)
		ex.depth = info.depth
		ex.dragLine = line
		ex.displayLabel = strings.TrimSpace(label)
		ex.parentIndent = info.parentIndent
		ex.unindentNum = info.unindentNum
		if info.depth > 0 {
			if indent := p.marker(info.contentStart, info.markerStart, ""); indent != nil {
				indent.set(markerCaretAfter)
			}
			p.listIndents = append(p.listIndents, liveListIndent{line: line, depth: info.depth})
		}
	}
}

// listItemRenderable reports whether an item may render as a list:
// top-level items must sit flush at the content edge with no leading spaces,
// while nested items require a renderable parent item.
func listItemRenderable(d *parser.Document, snap editor.Snapshot, itemIdx int) bool {
	b := d.Block(itemIdx)
	if b.Kind != parser.Item {
		return false
	}
	line := snap.LineOf(b.Start)
	text := snap.Line(line)
	content := 0
	if prefix, _, _, ok := quoteLinePrefix(text); ok {
		content = len(prefix)
	}
	rel := b.Start - snap.LineStart(line)
	if rel < content || rel > len(text) || strings.Trim(text[content:rel], " \t") != "" {
		return false
	}
	list := d.Block(b.Parent)
	if list.Kind != parser.List {
		return false
	}
	if list.Parent > 0 && d.Block(list.Parent).Kind == parser.Item {
		return listItemRenderable(d, snap, list.Parent)
	}
	return rel == content
}

// listPrevSiblingItem returns the preceding Item block that block can nest under,
// either in the same list or at the end of an immediately preceding adjacent sibling list.
func listPrevSiblingItem(d *parser.Document, snap editor.Snapshot, block int) (int, bool) {
	item := d.Block(block)
	prev := 0
	for i := item.Parent + 1; i < block; i++ {
		if b := d.Block(i); b.Parent == item.Parent && b.Kind == parser.Item && listItemRenderable(d, snap, i) {
			prev = i
		}
	}
	if prev != 0 {
		return prev, true
	}
	listIdx := item.Parent
	list := d.Block(listIdx)
	var prevSibling int
	for i := range d.Children(list.Parent) {
		if i == listIdx {
			break
		}
		prevSibling = i
	}
	if prevSibling == 0 || d.Block(prevSibling).Kind != parser.List {
		return 0, false
	}
	prevList := d.Block(prevSibling)
	if snap.LineOf(max(prevList.Start, prevList.End-1))+1 < snap.LineOf(list.Start) {
		return 0, false
	}
	lastItem := 0
	for i := range d.Children(prevSibling) {
		if d.Block(i).Kind == parser.Item && listItemRenderable(d, snap, i) {
			lastItem = i
		}
	}
	return lastItem, lastItem != 0
}

// listCanIndent reports whether a tab can indent a list item: an item
// must come before it to nest it under. A first item has no item above
// it, and would leave the list as a code block or a paragraph.
func listCanIndent(d *parser.Document, snap editor.Snapshot, block int) bool {
	_, ok := listPrevSiblingItem(d, snap, block)
	return ok
}

// listStartsNewNested reports whether indenting block starts a nested
// list, rather than continuing one at the end of the item above it.
func listStartsNewNested(d *parser.Document, snap editor.Snapshot, block int) bool {
	item := d.Block(block)
	prev, ok := listPrevSiblingItem(d, snap, block)
	if !ok {
		return true
	}
	last := 0
	for i := range d.Children(prev) {
		last = i
	}
	if last == 0 {
		return true
	}
	list := d.Block(item.Parent)
	b := d.Block(last)
	return b.Kind != parser.List || b.Ordered != list.Ordered || b.Marker != list.Marker
}

// listUnindentNumber returns the number an ordered item takes when it
// leaves its nested list for the list of the item above it, or 0 when
// it is not that list's first item.
func listUnindentNumber(d *parser.Document, block int) int {
	item := d.Block(block)
	list := d.Block(item.Parent)
	for i := item.Parent + 1; i < block; i++ {
		if b := d.Block(i); b.Parent == item.Parent && b.Kind == parser.Item {
			return 0
		}
	}
	parent := d.Block(list.Parent)
	if parent.Kind != parser.Item {
		return 0
	}
	outer := d.Block(parent.Parent)
	if outer.Kind != parser.List {
		return 0
	}
	index := 0
	for i := range d.Children(parent.Parent) {
		if i == list.Parent {
			break
		}
		if b := d.Block(i); b.Kind == parser.Item {
			index++
		}
	}
	return outer.Number + index + 1
}

// liveCodeBlockReady keeps a fence as source until its closing fence exists.
func liveCodeBlockReady(snap editor.Snapshot, block *parser.Block) bool {
	first := snap.LineOf(block.Start)
	line := snap.Line(first)
	if _, content, quoted := nestedQuoteLineContent(line); quoted {
		line = content
	}
	ch, fence, fenced := openingCodeFence(line)
	if !fenced {
		return true
	}
	last := snap.LineOf(max(block.Start, block.End-1))
	for line := first + 1; line <= last; line++ {
		text := snap.Line(line)
		if _, content, quoted := nestedQuoteLineContent(text); quoted {
			text = content
		}
		if codeFence(text, ch, fence, true) {
			return true
		}
	}
	return false
}

func liveInlineTag(raw string) bool {
	tag := strings.ToLower(strings.Trim(raw, "</> \t"))
	switch tag {
	case "b", "strong", "em", "i", "del", "s", "code", "sub", "sup", "u", "mark", "kbd", "small":
		return true
	}
	return strings.HasPrefix(raw, "<!--")
}

func (p *liveProjection) markFullLineHidden(line int) {
	if p.fullLineHidden == nil {
		p.fullLineHidden = map[int]bool{}
	}
	p.fullLineHidden[line] = true
}

func (p *liveProjection) table(snap editor.Snapshot, table int) {
	d := p.doc
	source := d.Source()
	tableBlock := d.Block(table)
	last := -1
	var rows []liveTableRow
	for r := range d.Children(table) {
		row := d.Block(r)
		line := snap.LineOf(row.Start)
		if last >= 0 && line > last+1 {
			for dl := last + 1; dl < line; dl++ {
				p.markFullLineHidden(dl)
			}
			p.marker(snap.LineStart(last+1), snap.LineStart(line), "")
		}
		last = line
		view := liveTableRow{liveRange: liveRange{row.Start, snap.LineEnd(line)}, header: row.Header}
		column := 0
		for c := range d.Children(r) {
			b := d.Block(c)
			align := parser.AlignLeft
			if column < len(tableBlock.Align) {
				align = tableBlock.Align[column]
			}
			start, end := b.Start, b.End
			if start == b.End && start > row.Start && start < view.end && source[start] == '|' {
				// Keep one padding character as the editable range of an empty cell.
				if ch := source[start-1]; ch == ' ' || ch == '\t' {
					start--
				}
			}
			if b.Start < b.End {
				// 保留用户键入的尾随空格，最后一个空格仍作为竖线前的排版间隔
				for end < view.end && (source[end] == ' ' || source[end] == '\t') {
					end++
				}
				if end > b.End && end < view.end && source[end] == '|' {
					end--
				}
			}
			inlines := d.Inlines(c)
			p.collectFormats(inlines, 0)
			p.collectInlineSyntax(source, inlines, 0)
			displayEnd := end
			if start == end && end < view.end && source[end] == '|' {
				// 相邻竖线之间没有源字符，借分隔符排出这个空单元格
				displayEnd++
			}
			view.cells = append(view.cells, liveTableCell{
				liveRange: liveRange{start, end}, displayEnd: displayEnd, inlines: inlines, align: align, empty: b.Start == b.End,
			})
			column++
		}
		rows = append(rows, view)
	}
	if last == snap.LineOf(d.Block(table).Start) && last+1 < snap.LineCount() {
		p.markFullLineHidden(last + 1)
		p.marker(snap.LineStart(last+1), snap.LineStart(last+2), "")
	}
	p.tables = append(p.tables, rows)
}
