package ui

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/mdxeditor"
	"github.com/egoist/mygo/ui/markdown/parser"

	mdxmd "mdx/internal/markdown"
	markdownview "mdx/internal/markdownview"
)

type liveRange struct{ start, end int }

func (r liveRange) contains(at int) bool { return r.start <= at && at < r.end }

func (r liveRange) containsCaret(at int) bool { return r.start <= at && at <= r.end }

type liveLines struct{ first, last int }

func (r liveLines) contains(line int) bool { return r.first <= line && line <= r.last }

type liveQuote struct {
	liveLines
	depth int
}

type liveMarker struct {
	editor.Replacement
	ordered      bool
	unordered    bool
	task         parser.Task
	depth        int
	block        int
	dragLine     int
	inline       bool
	image        bool
	formula      string
	displayLabel string
}

type liveBlock struct {
	liveRange
	kind      parser.Kind
	text      string
	note      int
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

type liveProjection struct {
	doc          *parser.Document
	markers      []liveMarker
	headings     []editor.LineStyle
	blocks       []liveBlock
	links        []liveLink
	fences       []liveRange
	quotes       []liveQuote
	quoteLines   []int
	quoteDepths  []int
	blankLines   []int
	contentLines liveLines
	tables       [][]liveTableRow
	strikes      []liveRange
	codeSpans    []liveRange
	inlineSpans  []liveRange
	inlineSyntax []liveInlineSyntax
	formats      liveFormatSpans
	hidden       []liveRange
	hiddenPrefix []int
}

type liveTableCell struct {
	liveRange
	inlines []parser.Inline
	align   parser.Align
	empty   bool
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

func (p *liveProjection) marker(start, end int, text string) *liveMarker {
	if start < end {
		p.markers = append(p.markers, liveMarker{
			Replacement: editor.Replacement{Start: start, End: end, Text: text},
		})
		return &p.markers[len(p.markers)-1]
	}
	return nil
}

func (p *liveProjection) read(snap editor.Snapshot, th *markdownview.Theme) {
	d := p.doc
	src := snap.String()
	d.Set(src)
	p.markers = p.markers[:0]
	p.headings = p.headings[:0]
	p.blocks = p.blocks[:0]
	p.links = p.links[:0]
	p.fences = p.fences[:0]
	p.quotes = p.quotes[:0]
	p.quoteLines = p.quoteLines[:0]
	p.quoteDepths = p.quoteDepths[:0]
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
	p.contentLines = liveLines{first: snap.LineCount(), last: -1}
	for line := 0; line < snap.LineCount(); line++ {
		if strings.TrimSpace(snap.Line(line)) == "" {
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
	ordinals := map[int]int{}
	coveredUntil := 0
	spans := mdxmd.PreviewBoldCodeMarkers(src, d)
	for i := 0; i < len(spans); i += 2 {
		if mark := p.marker(spans[i].Start, spans[i].End, ""); mark != nil {
			mark.inline = true
		}
		if i+1 >= len(spans) {
			continue
		}
		if mark := p.marker(spans[i+1].Start, spans[i+1].End, ""); mark != nil {
			mark.inline = true
		}
	}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start < coveredUntil || b.Start >= b.End && b.Kind != parser.Quote && b.Kind != parser.Heading {
			continue
		}
		line := snap.LineOf(b.Start)
		switch b.Kind {
		case parser.Heading:
			prefix := liveHeadingPrefix(snap.Line(line))
			if prefix == 0 {
				continue
			}
			style := liveHeading(th, line, b.Level)
			in := d.Inlines(i)
			if len(in) > 0 {
				style.Navigation.TextStart = in[0].Start - snap.LineStart(line)
				p.marker(b.Start, in[0].Start, "")
				p.marker(in[len(in)-1].End, snap.LineEnd(snap.LineOf(b.End)), "")
			} else {
				style.Navigation.TextStart = prefix
				p.marker(snap.LineStart(line), snap.LineStart(line)+prefix, "")
			}
			p.headings = append(p.headings, style)
		case parser.Item:
			if !listMarkerAtLineStart(snap, b.Start) {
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
				mark = orderedListLabel(list.Number+ordinals[b.Parent], mdxmd.ListDepth(d, b.Parent), list.Marker)
				ordinals[b.Parent]++
			}
			if end >= b.End || src[end] != ' ' && src[end] != '\t' {
				continue
			}
			for end < b.End && (src[end] == ' ' || src[end] == '\t') {
				end++
			}
			task := parser.NoTask
			if b.Task != parser.NoTask && end+3 <= b.End && src[end] == '[' && src[end+2] == ']' {
				task = b.Task
				end += 3
				for end < b.End && (src[end] == ' ' || src[end] == '\t') {
					end++
				}
			}
			replacement := p.marker(b.Start, min(end, b.End), mark)
			if replacement != nil {
				replacement.CaretAfter = true
				replacement.ordered = list.Ordered
				replacement.unordered = !list.Ordered
				replacement.task = task
				replacement.depth = mdxmd.ListDepth(d, b.Parent)
				replacement.block = i
				replacement.dragLine = line
				replacement.displayLabel = strings.TrimSpace(mark)
				if task != parser.NoTask {
					replacement.unordered = false
					replacement.displayLabel = "任务"
				}
			}
		case parser.Quote:
			parentIdx := b.Parent
			if parentIdx <= 0 || d.Block(parentIdx).Kind != parser.Quote {
				p.quoteMarkers(snap, src, b.Start, b.End)
			} else {
				first, last := snap.LineOf(b.Start), snap.LineOf(max(b.Start, b.End-1))
				p.quotes = append(p.quotes, liveQuote{liveLines{first, last}, quoteBlockDepth(d, i)})
			}
		case parser.Table:
			p.table(snap, i)
			i = b.Next - 1
			continue
		case parser.CodeBlock, parser.MathBlock, parser.HTMLBlock, parser.Frontmatter, parser.ThematicBreak, parser.FootnoteDefinition:
			if b.Kind == parser.CodeBlock {
				if !liveCodeBlockReady(snap, b) {
					continue
				}
				p.fences = append(p.fences, liveRange{b.Start, snap.LineEnd(snap.LineOf(b.End)) + 1})
			}
			images, imageBlock := mdxmd.ExtractImageBlock(d, i)
			if b.Kind != parser.HTMLBlock || imageBlock || supportedLiveHTML(d.Lines(i)) {
				end := snap.LineEnd(snap.LineOf(b.End))
				if b.Kind == parser.HTMLBlock {
					if n, ok := mdxmd.HTMLContainerEnd(src[b.Start:]); ok {
						end = snap.LineEnd(snap.LineOf(b.Start + n))
						coveredUntil = end
					}
				}
				p.blocks = append(p.blocks, liveBlock{
					liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end],
					note: noteNumbers[parser.NormalizeLabel(b.Label())], images: images, imageOnly: imageBlock,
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
				end := snap.LineEnd(snap.LineOf(b.End))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end], images: images, imageOnly: true})
				continue
			}
			if images, imageEnd, ok := mdxmd.ExtractLeadingImageBlock(d, i); ok {
				end := snap.LineEnd(snap.LineOf(max(imageEnd-1, b.Start)))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end], images: images})
				p.inline(snap, d.Inlines(i), noteNumbers, end)
				continue
			}
			if mdxmd.HasRichInlineHTML(d, i) {
				end := snap.LineEnd(snap.LineOf(b.End))
				p.blocks = append(p.blocks, liveBlock{liveRange: liveRange{b.Start, end}, kind: b.Kind, text: src[b.Start:end]})
				continue
			}
		}
		p.inline(snap, d.Inlines(i), noteNumbers, 0)
	}
	sort.SliceStable(p.quotes, func(i, j int) bool {
		if p.quotes[i].last == p.quotes[j].last {
			return p.quotes[i].first < p.quotes[j].first
		}
		return p.quotes[i].last < p.quotes[j].last
	})
	p.dropBlankLinesInFences(snap)
	p.buildHidden()
}

// buildHidden records hidden inline markers so format spans and
// selections can be compared by their visible text.
func (p *liveProjection) buildHidden() {
	p.hidden = p.hidden[:0]
	for _, mark := range p.markers {
		if !mark.inline || mark.Text != "" || mark.Start >= mark.End {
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
	i := sort.Search(len(p.hidden), func(i int) bool { return p.hidden[i].end > at })
	if i < len(p.hidden) && p.hidden[i].start < at {
		return p.hidden[i].start - p.hiddenPrefix[i]
	}
	return at - p.hiddenPrefix[i]
}

// visibleSourceRange trims hidden inline markers at the edges of a
// selection so wrapping keeps them outside the new markers.
func (p *liveProjection) visibleSourceRange(start, end int) (int, int) {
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

func liveHeading(th *markdownview.Theme, line, level int) editor.LineStyle {
	style := th.Headings[level-1]
	return editor.LineStyle{
		Line:       line,
		Font:       editor.Font{Size: th.FontSize * style.Size, Weight: int(style.Weight)},
		LineHeight: th.LineHeight,
		Navigation: editor.LineNavigation{Group: level},
	}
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

func (p *liveProjection) quoteMarkers(snap editor.Snapshot, src string, start, end int) {
	first, last := snap.LineOf(start), snap.LineOf(max(start, end-1))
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
	// The parser's source range can stop before trailing empty quote lines.
	for last+1 < snap.LineCount() {
		if _, content, ok := quoteLineContent(snap.Line(last + 1)); !ok || strings.TrimSpace(content) != "" {
			break
		}
		last++
	}
	p.quotes = append(p.quotes, liveQuote{liveLines{first, last}, 1})
	depth := 1
	for line := first; line <= last; line++ {
		lineStart := max(start, snap.LineStart(line))
		lineEnd := snap.LineEnd(line)
		prefix, lineDepth, _, ok := quoteLinePrefix(snap.Slice(lineStart, lineEnd))
		p.quoteLines = append(p.quoteLines, line)
		if ok {
			depth = lineDepth
			if mark := p.marker(lineStart, lineStart+len(prefix), ""); mark != nil {
				mark.CaretAfter = true
			}
		}
		p.quoteDepths = append(p.quoteDepths, depth)
	}
}

func (p *liveProjection) inline(snap editor.Snapshot, in []parser.Inline, notes map[string]int, from int) {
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
		case parser.Strong, parser.Emphasis, parser.Strikethrough, parser.Link:
			if node.Kind == parser.Link && node.Dest != "" && !node.Pending {
				p.links = append(p.links, liveLink{liveRange{node.Start, node.End}, node.Dest})
			}
			if i+1 < node.Next {
				inner := liveRange{in[i+1].Start, in[node.Next-1].End}
				if inner.start < inner.end {
					p.inlineSpans = append(p.inlineSpans, inner)
				}
				if mark := p.marker(node.Start, in[i+1].Start, ""); mark != nil {
					mark.inline = true
				}
				if mark := p.marker(in[node.Next-1].End, node.End, ""); mark != nil {
					mark.inline = true
					mark.ClickAfter = true
				}
				if node.Kind == parser.Strikethrough {
					p.strikes = append(p.strikes, inner)
				}
			} else if node.Auto && src[node.Start] == '<' {
				if node.Start+1 < node.End-1 {
					p.inlineSpans = append(p.inlineSpans, liveRange{node.Start + 1, node.End - 1})
				}
				if mark := p.marker(node.Start, node.Start+1, ""); mark != nil {
					mark.inline = true
				}
				if mark := p.marker(node.End-1, node.End, ""); mark != nil {
					mark.inline = true
					mark.ClickAfter = true
				}
			}
		case parser.Code:
			n := 0
			for node.Start+n < node.End && src[node.Start+n] == '`' {
				n++
			}
			if node.Start+n < node.End-n {
				inner := liveRange{node.Start + n, node.End - n}
				p.codeSpans = append(p.codeSpans, inner)
				p.inlineSpans = append(p.inlineSpans, inner)
			}
			if mark := p.marker(node.Start, node.Start+n, ""); mark != nil {
				mark.inline = true
			}
			if mark := p.marker(node.End-n, node.End, ""); mark != nil {
				mark.inline = true
				mark.ClickAfter = true
			}
		case parser.FootnoteRef:
			if ord := notes[parser.NormalizeLabel(node.Text)]; ord > 0 {
				if mark := p.marker(node.Start, node.End, "["+strconv.Itoa(ord)+"]"); mark != nil {
					mark.inline = true
				}
			}
		case parser.Image:
			if strings.TrimSpace(node.Dest) == "" {
				continue
			}
			if mark := p.marker(node.Start, node.End, parser.PlainText(in[i+1:node.Next])); mark != nil {
				mark.inline = true
				mark.image = true
			}
		case parser.Math:
			if liveEscapedMath(src, node) {
				p.escapeAt(node.Start)
				p.escapeAt(node.End - 2)
				continue
			}
			if !node.Display && snap.LineOf(node.Start) == snap.LineOf(node.End) {
				if mark := p.marker(node.Start, node.End, node.Text); mark != nil {
					mark.inline = true
					mark.formula = node.Text
				}
			}
		case parser.HTML:
			if liveInlineTag(node.Text) {
				if mark := p.marker(node.Start, node.End, ""); mark != nil {
					mark.inline = true
					mark.ClickAfter = strings.HasPrefix(node.Text, "</")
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
		mark.inline = true
	}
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

// listMarkerAtLineStart reports whether a list item's marker is the
// line's first content, after indentation and quote markers: a marker
// after other text, as in 1. - or - 1., stays text.
func listMarkerAtLineStart(snap editor.Snapshot, at int) bool {
	line := snap.LineOf(at)
	text := snap.Line(line)
	content := 0
	if prefix, _, _, ok := quoteLinePrefix(text); ok {
		content = len(prefix)
	}
	rel := at - snap.LineStart(line)
	if rel < content || rel > len(text) {
		return false
	}
	return strings.Trim(text[content:rel], " \t") == ""
}

// listCanIndent reports whether a tab can indent a list item: an item
// must come before it to nest it under. A first item has no item above
// it, and would leave the list as a code block or a paragraph.
func listCanIndent(d *parser.Document, block int) bool {
	item := d.Block(block)
	for i := item.Parent + 1; i < block; i++ {
		if b := d.Block(i); b.Parent == item.Parent && b.Kind == parser.Item {
			return true
		}
	}
	return false
}

// listStartsNewNested reports whether indenting block starts a nested
// list, rather than continuing one at the end of the item above it.
func listStartsNewNested(d *parser.Document, block int) bool {
	item := d.Block(block)
	prev := 0
	for i := item.Parent + 1; i < block; i++ {
		if b := d.Block(i); b.Parent == item.Parent && b.Kind == parser.Item {
			prev = i
		}
	}
	if prev == 0 {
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
	if _, content, quoted := quoteLineContent(line); quoted {
		line = content
	}
	ch, fence, fenced := openingCodeFence(line)
	if !fenced {
		return true
	}
	last := snap.LineOf(max(block.Start, block.End-1))
	for line := first + 1; line <= last; line++ {
		text := snap.Line(line)
		if _, content, quoted := quoteLineContent(text); quoted {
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
			view.cells = append(view.cells, liveTableCell{liveRange: liveRange{start, end}, inlines: inlines, align: align, empty: b.Start == b.End})
			column++
		}
		rows = append(rows, view)
	}
	if last == snap.LineOf(d.Block(table).Start) && last+1 < snap.LineCount() {
		p.marker(snap.LineStart(last+1), snap.LineStart(last+2), "")
	}
	p.tables = append(p.tables, rows)
}
