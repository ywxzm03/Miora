package ui

import (
	"crypto/sha256"
	"html"
	"slices"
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
	windowed       bool // 是否启用大文档视窗投影
	winFirst       int  // 视窗覆盖首行（含）
	winLast        int  // 视窗覆盖末行（含）
	winBase        int  // snap.LineStart(winFirst)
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
	linkIntern     map[string]string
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
	p.linkIntern = nil
}

// windowCovers 判断当前视窗是否完整覆盖光标且距离视口边界尚有安全余量
func (p *liveProjection) windowCovers(visFirst, visLast, focusLine, lineCount int) bool {
	if !p.windowed {
		return true
	}
	if focusLine < p.winFirst || focusLine > p.winLast {
		return false
	}
	if visFirst >= 0 && visLast >= visFirst && visFirst < lineCount {
		if p.winFirst > 0 && visFirst < p.winFirst+liveWindowMargin {
			return false
		}
		if p.winLast < lineCount-1 && visLast > p.winLast-liveWindowMargin {
			return false
		}
	}
	return true
}

// docView 返回当前投影对应的 AST 及其字节基准与行窗范围；大文档仅解析当前窗口，避免全篇解析
func (p *liveProjection) docView(snap editor.Snapshot) (d *parser.Document, baseOff, winFirst, winLast, winSrcLen int) {
	if p.loaded && p.version == snap.Version() {
		winFirst, winLast = p.winFirst, p.winLast
		baseOff = p.winBase
		winEnd := snap.LineEnd(winLast)
		srcLen := winEnd - baseOff
		if p.doc != nil {
			if srcLen > len(p.doc.Source()) {
				srcLen = len(p.doc.Source())
			}
			return p.doc, baseOff, winFirst, winLast, srcLen
		}
		seg := snap.Slice(baseOff, winEnd)
		doc := parser.New(mdxmd.PreviewExtensions)
		doc.Set(seg)
		return doc, baseOff, winFirst, winLast, len(seg)
	}
	p.read(snap)
	if p.doc != nil {
		return p.doc, 0, 0, max(0, snap.LineCount()-1), snap.Len()
	}
	seg := snap.String()
	doc := parser.New(mdxmd.PreviewExtensions)
	doc.Set(seg)
	return doc, 0, 0, max(0, snap.LineCount()-1), len(seg)
}

func (p *liveProjection) read(snap editor.Snapshot) {
	p.readRange(snap, 0, max(0, snap.LineCount()-1), false, liveLines{}, "")
}

func (p *liveProjection) readWindow(snap editor.Snapshot, winFirst, winLast int, contentLines liveLines, extraRefDefs string) {
	p.readRange(snap, winFirst, winLast, true, contentLines, extraRefDefs)
}

func (p *liveProjection) readRange(snap editor.Snapshot, winFirst, winLast int, windowed bool, docContentLines liveLines, extraRefDefs string) {
	if windowed {
		if p.loaded && p.windowed && p.version == snap.Version() && p.winFirst == winFirst && p.winLast == winLast {
			return
		}
	} else if p.loaded && !p.windowed && (p.version == snap.Version() || p.matchesSnapshot(snap)) {
		p.version = snap.Version()
		return
	}
	initialLoad := !p.loaded
	p.loaded, p.version = true, snap.Version()
	p.windowed = windowed
	p.winFirst, p.winLast = winFirst, winLast
	p.hiddenReady = false
	if p.doc == nil {
		p.doc = parser.New(mdxmd.PreviewExtensions)
	}
	d := p.doc
	baseOff := 0
	var winSrc string
	if windowed {
		baseOff = snap.LineStart(winFirst)
		winSrc = snap.Slice(baseOff, snap.LineEnd(winLast))
		p.sourceLen = 0
	} else {
		winSrc = snap.String()
		p.sourceLen = len(winSrc)
		p.sourceHash = sha256.Sum256([]byte(winSrc))
	}
	p.winBase = baseOff
	winSrcLen := len(winSrc)
	parseSrc := winSrc
	if windowed && extraRefDefs != "" && strings.Contains(winSrc, "[") {
		parseSrc = winSrc + "\n\n" + extraRefDefs
	}
	d.Set(parseSrc)
	src := d.Source()
	if winSrcLen > len(src) {
		winSrcLen = len(src)
	}
	p.source.Reset(src[:winSrcLen])
	lineOfLocal := func(localOff int) int {
		if localOff < 0 {
			localOff = 0
		}
		if localOff > winSrcLen {
			localOff = winSrcLen
		}
		return winFirst + p.source.LineOf(localOff)
	}
	hasListCandidate := false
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
	if windowed {
		p.contentLines = docContentLines
		for rel, text := range p.source.Lines {
			if strings.TrimSpace(text) == "" {
				p.blankLines = append(p.blankLines, winFirst+rel)
				continue
			}
			if !hasListCandidate {
				content := text
				if text[0] == '>' || text[0] == ' ' || text[0] == '\t' {
					if _, c, quoted := nestedQuoteLineContent(text); quoted {
						content = c
					}
				}
				if mayStartList(content) {
					hasListCandidate = true
				}
			}
		}
	} else {
		p.contentLines = liveLines{first: snap.LineCount(), last: -1}
		for rel, text := range p.source.Lines {
			line := winFirst + rel
			if strings.TrimSpace(text) == "" {
				p.blankLines = append(p.blankLines, line)
			} else {
				p.contentLines.first = min(p.contentLines.first, line)
				p.contentLines.last = line
				if !hasListCandidate {
					content := text
					if text[0] == '>' || text[0] == ' ' || text[0] == '\t' {
						if _, c, quoted := nestedQuoteLineContent(text); quoted {
							content = c
						}
					}
					if mayStartList(content) {
						hasListCandidate = true
					}
				}
			}
		}
	}
	var syntheticLists map[int]liveSyntheticList
	var syntheticShifts map[int]liveSyntheticListShift
	if hasListCandidate {
		syntheticLists, syntheticShifts = p.findSyntheticLists(d, snap, winFirst, winLast, baseOff, winSrcLen)
	}
	var noteNumbers map[string]int
	if strings.Contains(src[:winSrcLen], "[^") {
		noteNumbers = indexFootnoteNumbers(d)
	}
	if p.linkIntern == nil {
		p.linkIntern = map[string]string{}
	} else {
		clear(p.linkIntern)
	}
	linkIntern := p.linkIntern
	var ordinals map[int]int
	coveredUntil := 0
	spans := mdxmd.PreviewBoldCodeMarkers(src[:winSrcLen], d)
	for i := 0; i < len(spans); i += 2 {
		if spans[i].Start >= winSrcLen {
			continue
		}
		if mark := p.marker(baseOff+spans[i].Start, baseOff+min(spans[i].End, winSrcLen), ""); mark != nil {
			mark.set(markerInline)
		}
		if i+1 >= len(spans) || spans[i+1].Start >= winSrcLen {
			continue
		}
		if mark := p.marker(baseOff+spans[i+1].Start, baseOff+min(spans[i+1].End, winSrcLen), ""); mark != nil {
			mark.set(markerInline)
		}
	}
	var quoteLines map[int]liveQuoteLine
	var coveredLines []bool
	spanLines := winLast - winFirst + 1
	if strings.Contains(src[:winSrcLen], "]:") {
		coveredLines = make([]bool, max(1, spanLines))
	}
	markCovered := func(first, last int) {
		lo := max(0, first-winFirst)
		hi := min(len(coveredLines)-1, last-winFirst)
		for idx := lo; idx <= hi; idx++ {
			coveredLines[idx] = true
		}
	}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start >= winSrcLen {
			break
		}
		bEndLocal := min(b.End, winSrcLen)
		bStart := baseOff + b.Start
		bEnd := baseOff + bEndLocal
		if b.Kind == parser.List && b.Ordered && b.Start < bEndLocal {
			p.orderedLists = append(p.orderedLists, liveLines{
				first: lineOfLocal(b.Start),
				last:  lineOfLocal(max(b.Start, bEndLocal-1)),
			})
		}
		if len(coveredLines) > 0 && b.Start < bEndLocal && b.Parent == 0 {
			markCovered(lineOfLocal(b.Start), lineOfLocal(max(b.Start, bEndLocal-1)))
		}
		if b.Start < coveredUntil || b.Start >= bEndLocal && b.Kind != parser.Quote && b.Kind != parser.Heading {
			continue
		}
		line := lineOfLocal(b.Start)
		switch b.Kind {
		case parser.Heading:
			lineStart := snap.LineStart(line)
			lineEnd := snap.LineEnd(line)
			prefix := liveHeadingPrefix(snap.Slice(bStart, lineEnd))
			if prefix > 0 {
				heading := liveHeadingLine{line: line, level: b.Level}
				prefixStart := headingPrefixStart(snap, line, bStart)
				in := d.Inlines(i)
				prefixEnd := bStart + prefix
				if len(in) > 0 {
					prefixEnd = baseOff + in[0].Start
					tailStart := baseOff + in[0].End
					for _, node := range in[1:] {
						if baseOff+node.End > tailStart {
							tailStart = baseOff + node.End
						}
					}
					if tailEnd := snap.LineEnd(lineOfLocal(bEndLocal)); tailStart < tailEnd && strings.Contains(snap.Slice(tailStart, tailEnd), "#") {
						p.marker(tailStart, tailEnd, "")
					}
				}
				heading.textStart = prefixEnd - lineStart
				if mark := p.marker(prefixStart, prefixEnd, ""); mark != nil {
					mark.set(markerCaretAfter)
				}
				p.headings = append(p.headings, heading)
			} else if !mdxmd.IsSingleDashSetextHeading(src[:winSrcLen], b) {
				lastLine := lineOfLocal(max(b.Start, bEndLocal-1))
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
			if !listItemRenderable(d, snap, i, baseOff) {
				continue
			}
			list := d.Block(b.Parent)
			mark := "• "
			end := b.Start + 1
			if list.Ordered {
				for end < bEndLocal && src[end] != '.' && src[end] != ')' {
					end++
				}
				end++
				startNum := list.Number
				if shift, ok := syntheticShifts[b.Parent]; ok {
					startNum = shift.startNum
				}
				if ordinals == nil {
					ordinals = map[int]int{}
				}
				mark = orderedListLabel(startNum+ordinals[b.Parent], mdxmd.ListDepth(d, b.Parent), list.Marker)
				ordinals[b.Parent]++
			}
			if end >= bEndLocal || src[end] != ' ' && src[end] != '\t' {
				continue
			}
			for end < bEndLocal && (src[end] == ' ' || src[end] == '\t') {
				end++
			}
			task := parser.NoTask
			taskOffset := -1
			if b.Task != parser.NoTask && end+3 <= bEndLocal && src[end] == '[' && src[end+2] == ']' {
				task = b.Task
				taskOffset = baseOff + end + 1
				end += 3
				for end < bEndLocal && (src[end] == ' ' || src[end] == '\t') {
					end++
				}
			}
			depth := mdxmd.ListDepth(d, b.Parent)
			if depth > 0 {
				content := snap.LineStart(line)
				if prefix, _, quoted := nestedQuoteLineContent(snap.Line(line)); quoted {
					content += len(prefix)
				}
				if indent := p.marker(content, bStart, ""); indent != nil {
					indent.set(markerCaretAfter)
				}
				p.listIndents = append(p.listIndents, liveListIndent{line: line, depth: depth})
			}
			replacement := p.marker(bStart, baseOff+min(end, bEndLocal), mark)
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
			if quoteLines == nil {
				quoteLines = map[int]liveQuoteLine{}
			}
			p.collectQuote(snap, d, i, bStart, bEnd, quoteLines, syntheticLists)
		case parser.Table:
			p.table(snap, i, baseOff)
			i = b.Next - 1
			continue
		case parser.FootnoteDefinition:
			if lineEnd := snap.LineEnd(line); bStart < lineEnd {
				head := snap.Slice(bStart, lineEnd)
				if colon := strings.Index(head, "]:"); colon >= 0 {
					end := bStart + colon + 2
					for end < lineEnd && (src[end-baseOff] == ' ' || src[end-baseOff] == '\t') {
						end++
					}
					label := b.Label()
					if note := noteNumbers[parser.NormalizeLabel(label)]; note > 0 {
						label = strconv.Itoa(note)
					}
					if mark := p.marker(bStart, end, "["+label+"] "); mark != nil {
						mark.set(markerCaretAfter | markerHasFootnote)
						p.ensureExtra(mark).footnote = "[" + label + "]"
					}
				}
			}
			continue
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock, parser.Frontmatter, parser.ThematicBreak:
			if b.Kind == parser.CodeBlock {
				if !liveCodeBlockReady(snap, b, baseOff) {
					continue
				}
				p.fences = append(p.fences, liveRange{bStart, snap.LineEnd(lineOfLocal(bEndLocal)) + 1})
				firstLine := lineOfLocal(b.Start)
				lastLine := lineOfLocal(max(b.Start, bEndLocal-1))
				firstText := snap.Slice(bStart, snap.LineEnd(firstLine))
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
				end := snap.LineEnd(lineOfLocal(bEndLocal))
				if b.Kind == parser.HTMLBlock {
					if n, ok := mdxmd.HTMLContainerEnd(src[b.Start:winSrcLen]); ok {
						end = snap.LineEnd(lineOfLocal(b.Start + n))
						coveredUntil = end - baseOff
					}
				}
				if b.Kind != parser.CodeBlock {
					firstLine := lineOfLocal(b.Start)
					lastLine := lineOfLocal(max(b.Start, end-baseOff))
					for ln := firstLine; ln <= lastLine; ln++ {
						p.markFullLineHidden(ln)
					}
				}
				p.blocks = append(p.blocks, liveBlock{
					liveRange: liveRange{bStart, end}, kind: b.Kind, text: snap.Slice(bStart, end),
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
				end := snap.LineEnd(lineOfLocal(bEndLocal))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{bStart, end}, kind: b.Kind, text: snap.Slice(bStart, end), images: images, imageOnly: true})
				continue
			}
			if images, imageEnd, ok := mdxmd.ExtractLeadingImageBlock(d, i); ok {
				end := snap.LineEnd(lineOfLocal(max(imageEnd-1, b.Start)))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{bStart, end}, kind: b.Kind, text: snap.Slice(bStart, end), images: images})
				p.inline(snap, d.Inlines(i), noteNumbers, linkIntern, end-baseOff, baseOff)
				continue
			}
			if needsLiveRichHTMLBlock(d, i) {
				end := snap.LineEnd(lineOfLocal(bEndLocal))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{bStart, end}, kind: b.Kind, text: snap.Slice(bStart, end)})
				continue
			}
			p.detectDefinitionList(snap, b, line, winFirst, winSrcLen)
		}
		p.inline(snap, d.Inlines(i), noteNumbers, linkIntern, 0, baseOff)
	}
	if len(syntheticLists) != 0 {
		p.addSyntheticLists(snap, syntheticLists, winFirst, winLast)
	}
	p.finalizeQuotes(snap, quoteLines)
	if len(coveredLines) > 0 {
		p.collectLinkRefDefLines(snap, coveredLines, winFirst, winLast)
	}
	sort.Ints(p.hiddenLines)
	slices.SortStableFunc(p.markers, func(a, b liveMarker) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		return a.End - b.End
	})
	sort.SliceStable(p.quotes, func(i, j int) bool {
		if p.quotes[i].last == p.quotes[j].last {
			return p.quotes[i].first < p.quotes[j].first
		}
		return p.quotes[i].last < p.quotes[j].last
	})
	p.dropBlankLinesInFences(snap)
	if len(p.blocks) > 0 {
		if windowed {
			p.refDefs = extraRefDefs
		} else {
			p.refDefs = mdxmd.ExtractLinkRefDefs(src[:winSrcLen])
		}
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
	src := d.Source()
	if b.Start >= b.End || b.End > len(src) || strings.IndexByte(src[b.Start:b.End], '<') < 0 {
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

func (p *liveProjection) collectLinkRefDefLines(snap editor.Snapshot, covered []bool, winFirst, winLast int) {
	for line := winFirst; line <= winLast; {
		if covered[line-winFirst] {
			line++
			continue
		}
		trimmed := strings.TrimLeft(snap.Line(line), " \t")
		if trimmed == "" || trimmed[0] != '[' || !strings.Contains(trimmed, "]:") {
			line++
			continue
		}
		for line <= winLast && !covered[line-winFirst] && strings.TrimSpace(snap.Line(line)) != "" {
			p.hiddenLines = append(p.hiddenLines, line)
			line++
		}
	}
}

func (p *liveProjection) detectDefinitionList(snap editor.Snapshot, b *parser.Block, first, winFirst, winSrcLen int) {
	last := winFirst + p.source.LineOf(min(max(b.Start, b.End-1), winSrcLen))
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

func (p *liveProjection) inline(snap editor.Snapshot, in []parser.Inline, notes map[string]int, linkIntern map[string]string, from, baseOff int) {
	p.collectFormats(in, from, baseOff)
	p.collectInlineSyntax(p.doc.Source(), in, from, baseOff)
	src := p.doc.Source()
	for i, node := range in {
		if node.Start >= node.End || node.End <= from {
			continue
		}
		switch node.Kind {
		case parser.Text:
			p.escapeMarkers(node, baseOff)
			p.entityMarkers(node, baseOff)
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Link:
			if node.Kind == parser.Link && node.Dest != "" && !node.Pending {
				dest := node.Dest
				if cached, ok := linkIntern[dest]; ok {
					dest = cached
				} else {
					dest = strings.Clone(dest)
					linkIntern[dest] = dest
				}
				p.links = append(p.links, liveLink{liveRange{baseOff + node.Start, baseOff + node.End}, dest})
			}
			if i+1 < node.Next {
				childEnd := in[i+1].End
				for k := i + 2; k < node.Next; k++ {
					if in[k].End > childEnd {
						childEnd = in[k].End
					}
				}
				inner := liveRange{baseOff + in[i+1].Start, baseOff + childEnd}
				if inner.start < inner.end {
					p.inlineSpans = append(p.inlineSpans, inner)
				}
				if mark := p.marker(baseOff+node.Start, baseOff+in[i+1].Start, ""); mark != nil {
					mark.set(markerInline)
				}
				if mark := p.marker(baseOff+childEnd, baseOff+node.End, ""); mark != nil {
					mark.set(markerInline | markerClickAfter)
				}
				if node.Kind == parser.Strikethrough {
					p.strikes = append(p.strikes, inner)
				}
			} else if node.Auto && src[node.Start] == '<' {
				if node.Start+1 < node.End-1 {
					p.inlineSpans = append(p.inlineSpans, liveRange{baseOff + node.Start + 1, baseOff + node.End - 1})
				}
				if mark := p.marker(baseOff+node.Start, baseOff+node.Start+1, ""); mark != nil {
					mark.set(markerInline)
				}
				if mark := p.marker(baseOff+node.End-1, baseOff+node.End, ""); mark != nil {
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
				inner := liveRange{baseOff + innerStart, baseOff + innerEnd}
				p.codeSpans = append(p.codeSpans, liveCodeSpan{
					full:  liveRange{baseOff + node.Start, baseOff + node.End},
					inner: inner,
				})
				p.inlineSpans = append(p.inlineSpans, inner)
			}
			if mark := p.marker(baseOff+node.Start, baseOff+innerStart, ""); mark != nil {
				mark.set(markerInline | markerCode)
				if before, _ := utf8.DecodeLastRuneInString(src[:node.Start]); node.Start > 0 && innerStart < innerEnd {
					if !unicode.IsSpace(before) {
						mark.set(markerSpace)
					}
				}
			}
			if mark := p.marker(baseOff+innerEnd, baseOff+node.End, ""); mark != nil {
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
				if mark := p.marker(baseOff+node.Start, baseOff+node.End, "["+strconv.Itoa(ord)+"]"); mark != nil {
					mark.set(markerInline)
				}
			}
		case parser.Image:
			if strings.TrimSpace(node.Dest) == "" {
				continue
			}
			if mark := p.marker(baseOff+node.Start, baseOff+node.End, parser.PlainText(in[i+1:node.Next])); mark != nil {
				mark.set(markerInline | markerImage)
			}
		case parser.Math:
			if liveEscapedMath(src, node) {
				p.escapeAt(baseOff + node.Start)
				p.escapeAt(baseOff + node.End - 2)
				continue
			}
			if !node.Display && snap.LineOf(baseOff+node.Start) == snap.LineOf(baseOff+node.End) {
				if mark := p.marker(baseOff+node.Start, baseOff+node.End, node.Text); mark != nil {
					mark.set(markerInline | markerHasFormula)
					p.ensureExtra(mark).formula = node.Text
				}
			}
		case parser.HTML:
			if liveInlineTag(node.Text) {
				if mark := p.marker(baseOff+node.Start, baseOff+node.End, ""); mark != nil {
					mark.set(markerInline)
					if strings.HasPrefix(node.Text, "</") {
						mark.set(markerClickAfter)
					}
				}
			}
		}
	}
}

func (p *liveProjection) collectInlineSyntax(src string, in []parser.Inline, from, baseOff int) {
	for _, node := range in {
		if node.End <= from {
			continue
		}
		switch node.Kind {
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Code, parser.Link:
			p.addInlineSyntax(src, node, baseOff)
		}
	}
}

func (p *liveProjection) addInlineSyntax(src string, node parser.Inline, baseOff int) {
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
		full:    liveRange{baseOff + node.Start, baseOff + node.End},
		content: liveRange{baseOff + node.Start + open, baseOff + node.End - close},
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
func (p *liveProjection) collectFormats(in []parser.Inline, from, baseOff int) {
	for _, node := range in {
		if node.Start >= node.End || node.End <= from {
			continue
		}
		span := liveRange{baseOff + node.Start, baseOff + node.End}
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
func (p *liveProjection) escapeMarkers(node parser.Inline, baseOff int) {
	src := p.doc.Source()
	for i := node.Start; i+1 < node.End; i++ {
		if src[i] != '\\' || !liveEscapable(src[i+1]) {
			continue
		}
		p.escapeAt(baseOff + i)
		i++
	}
}

func (p *liveProjection) escapeAt(at int) {
	if mark := p.marker(at, at+1, ""); mark != nil {
		mark.set(markerInline)
	}
}

// entityMarkers decodes CommonMark HTML character references in rendered text.
func (p *liveProjection) entityMarkers(node parser.Inline, baseOff int) {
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
			if mark := p.marker(baseOff+i, baseOff+semi+1, decoded); mark != nil {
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

func recognizedListLines(d *parser.Document, snap editor.Snapshot, baseOff, winSrcLen int) map[int]liveListLine {
	lines := map[int]liveListLine{}
	ordinals := map[int]int{}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start >= winSrcLen {
			break
		}
		if b.Kind != parser.Item || !listItemRenderable(d, snap, i, baseOff) {
			continue
		}
		line := snap.LineOf(baseOff + b.Start)
		info, ok := parseListMarkerLine(snap, line)
		if !ok || info.markerStart != baseOff+b.Start || info.tokenEnd >= baseOff+min(b.End, winSrcLen) {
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

func (p *liveProjection) findSyntheticLists(d *parser.Document, snap editor.Snapshot, winFirst, winLast, baseOff, winSrcLen int) (map[int]liveSyntheticList, map[int]liveSyntheticListShift) {
	spanLines := max(1, winLast-winFirst+1)
	recognized := recognizedListLines(d, snap, baseOff, winSrcLen)
	skip := make([]bool, spanLines)
	inItem := make([]bool, spanLines)
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start >= winSrcLen {
			break
		}
		bEndLocal := min(b.End, winSrcLen)
		switch b.Kind {
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock, parser.Frontmatter, parser.ThematicBreak:
			first := snap.LineOf(baseOff+b.Start) - winFirst
			last := snap.LineOf(baseOff+max(b.Start, bEndLocal-1)) - winFirst
			for rel := max(0, first); rel <= last && rel < spanLines; rel++ {
				skip[rel] = true
			}
		case parser.Item:
			if !listItemRenderable(d, snap, i, baseOff) {
				continue
			}
			first := snap.LineOf(baseOff+b.Start) - winFirst
			last := snap.LineOf(baseOff+max(b.Start, bEndLocal-1)) - winFirst
			for rel := max(0, first); rel <= last && rel < spanLines; rel++ {
				inItem[rel] = true
			}
		}
	}
	var stack []liveListStackEntry
	quoteDepth := 0
	out := map[int]liveSyntheticList{}
	shifts := map[int]liveSyntheticListShift{}
	for line := winFirst; line <= winLast; line++ {
		rel := line - winFirst
		text := snap.Line(line)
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
		if rel < len(skip) && skip[rel] {
			if len(stack) > 0 && (rel >= len(inItem) || !inItem[rel]) {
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
			if (rel >= len(inItem) || !inItem[rel]) && liveLineIndentCols(text, contentRel) < top.contentIndent {
				stack = stack[:0]
			}
		}
	}
	return out, shifts
}

func (p *liveProjection) addSyntheticLists(snap editor.Snapshot, lists map[int]liveSyntheticList, winFirst, winLast int) {
	for line := winFirst; line <= winLast; line++ {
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
func listItemRenderable(d *parser.Document, snap editor.Snapshot, itemIdx, baseOff int) bool {
	b := d.Block(itemIdx)
	if b.Kind != parser.Item {
		return false
	}
	bStart := baseOff + b.Start
	line := snap.LineOf(bStart)
	text := snap.Line(line)
	content := 0
	if prefix, _, _, ok := quoteLinePrefix(text); ok {
		content = len(prefix)
	}
	rel := bStart - snap.LineStart(line)
	if rel < content || rel > len(text) || strings.Trim(text[content:rel], " \t") != "" {
		return false
	}
	list := d.Block(b.Parent)
	if list.Kind != parser.List {
		return false
	}
	if list.Parent > 0 && d.Block(list.Parent).Kind == parser.Item {
		return listItemRenderable(d, snap, list.Parent, baseOff)
	}
	return rel == content
}

// listPrevSiblingItem returns the preceding Item block that block can nest under,
// either in the same list or at the end of an immediately preceding adjacent sibling list.
func listPrevSiblingItem(d *parser.Document, snap editor.Snapshot, block, baseOff int) (int, bool) {
	item := d.Block(block)
	prev := 0
	for i := item.Parent + 1; i < block; i++ {
		if b := d.Block(i); b.Parent == item.Parent && b.Kind == parser.Item && listItemRenderable(d, snap, i, baseOff) {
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
	if snap.LineOf(baseOff+max(prevList.Start, prevList.End-1))+1 < snap.LineOf(baseOff+list.Start) {
		return 0, false
	}
	lastItem := 0
	for i := range d.Children(prevSibling) {
		if d.Block(i).Kind == parser.Item && listItemRenderable(d, snap, i, baseOff) {
			lastItem = i
		}
	}
	return lastItem, lastItem != 0
}

// listCanIndent reports whether a tab can indent a list item: an item
// must come before it to nest it under. A first item has no item above
// it, and would leave the list as a code block or a paragraph.
func listCanIndent(d *parser.Document, snap editor.Snapshot, block, baseOff int) bool {
	_, ok := listPrevSiblingItem(d, snap, block, baseOff)
	return ok
}

// listStartsNewNested reports whether indenting block starts a nested
// list, rather than continuing one at the end of the item above it.
func listStartsNewNested(d *parser.Document, snap editor.Snapshot, block, baseOff int) bool {
	item := d.Block(block)
	prev, ok := listPrevSiblingItem(d, snap, block, baseOff)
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
func liveCodeBlockReady(snap editor.Snapshot, block *parser.Block, baseOff int) bool {
	first := snap.LineOf(baseOff + block.Start)
	line := snap.Line(first)
	if _, content, quoted := nestedQuoteLineContent(line); quoted {
		line = content
	}
	ch, fence, fenced := openingCodeFence(line)
	if !fenced {
		return true
	}
	last := snap.LineOf(max(baseOff+block.Start, baseOff+block.End-1))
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

func (p *liveProjection) table(snap editor.Snapshot, table, baseOff int) {
	d := p.doc
	source := d.Source()
	tableBlock := d.Block(table)
	last := -1
	var rows []liveTableRow
	for r := range d.Children(table) {
		row := d.Block(r)
		line := snap.LineOf(baseOff + row.Start)
		if last >= 0 && line > last+1 {
			for dl := last + 1; dl < line; dl++ {
				p.markFullLineHidden(dl)
			}
			p.marker(snap.LineStart(last+1), snap.LineStart(line), "")
		}
		last = line
		view := liveTableRow{liveRange: liveRange{baseOff + row.Start, snap.LineEnd(line)}, header: row.Header}
		viewEndLocal := view.end - baseOff
		column := 0
		for c := range d.Children(r) {
			b := d.Block(c)
			align := parser.AlignLeft
			if column < len(tableBlock.Align) {
				align = tableBlock.Align[column]
			}
			start, end := b.Start, b.End
			if start == b.End && start > row.Start && start < viewEndLocal && source[start] == '|' {
				// Keep one padding character as the editable range of an empty cell.
				if ch := source[start-1]; ch == ' ' || ch == '\t' {
					start--
				}
			}
			if b.Start < b.End {
				// 保留用户键入的尾随空格，最后一个空格仍作为竖线前的排版间隔
				for end < viewEndLocal && (source[end] == ' ' || source[end] == '\t') {
					end++
				}
				if end > b.End && end < viewEndLocal && source[end] == '|' {
					end--
				}
			}
			inlines := d.Inlines(c)
			p.collectFormats(inlines, 0, baseOff)
			p.collectInlineSyntax(source, inlines, 0, baseOff)
			if baseOff != 0 && len(inlines) > 0 {
				shifted := make([]parser.Inline, len(inlines))
				copy(shifted, inlines)
				for k := range shifted {
					shifted[k].Start += baseOff
					shifted[k].End += baseOff
				}
				inlines = shifted
			}
			displayEnd := end
			if start == end && end < viewEndLocal && source[end] == '|' {
				// 相邻竖线之间没有源字符，借分隔符排出这个空单元格
				displayEnd++
			}
			view.cells = append(view.cells, liveTableCell{
				liveRange: liveRange{baseOff + start, baseOff + end}, displayEnd: baseOff + displayEnd, inlines: inlines, align: align, empty: b.Start == b.End,
			})
			column++
		}
		rows = append(rows, view)
	}
	if last == snap.LineOf(baseOff+d.Block(table).Start) && last+1 < snap.LineCount() {
		p.markFullLineHidden(last + 1)
		p.marker(snap.LineStart(last+1), snap.LineStart(last+2), "")
	}
	p.tables = append(p.tables, rows)
}
