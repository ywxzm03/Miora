package markdown

import (
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// mdxBlankLineSentinel marks blank lines inside matched <details> or <table>
// blocks during preview preprocessing so CommonMark keeps them as one HTMLBlock
// while strictly preserving source line counts.
const mdxBlankLineSentinel = "<!--mdx:blank-->"

// RestoreBlankLines restores blank-line sentinels injected by NormalizePreviewMarkdown.
func RestoreBlankLines(raw string) string {
	if !strings.Contains(raw, mdxBlankLineSentinel) {
		return raw
	}
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == mdxBlankLineSentinel {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

type DetailsBlock struct {
	Open           bool
	Summary        string
	BodyMarkdown   string
	BodyLineOffset int // 0-based line offset of BodyMarkdown relative to the <details> block start
}

// HTMLContainerEnd returns the closing offset of a details or table block.
func HTMLContainerEnd(src string) (int, bool) {
	tag := previewHTMLContainerTag(src)
	if tag == "" {
		return 0, false
	}
	start := strings.IndexByte(src, '<')
	after := findTagClose(src, start)
	if after < 0 {
		return 0, false
	}
	_, end := findMatchingCloseTag(src, after, tag, 0)
	return end, end > 0
}

func ParseDetailsBlock(raw string) (DetailsBlock, bool) {
	src := RestoreBlankLines(raw)
	trimmed := strings.TrimSpace(src)
	if !hasTagPrefix(trimmed, "details") {
		return DetailsBlock{}, false
	}

	openStart := strings.Index(src, "<")
	if openStart < 0 {
		return DetailsBlock{}, false
	}
	openEnd := findTagClose(src, openStart)
	if openEnd < 0 {
		return DetailsBlock{}, false
	}
	openTag := src[openStart:openEnd]
	attrs, isOpen := parseStartTagAttrs(openTag, "details")
	if !isOpen {
		return DetailsBlock{}, false
	}
	_, defaultOpen := attrs["open"]

	closeStart, closeEnd := findMatchingCloseTag(src, openEnd, "details", 0)
	if closeStart < 0 {
		return DetailsBlock{}, false
	}
	if strings.TrimSpace(src[closeEnd:]) != "" {
		return DetailsBlock{}, false
	}

	innerStart := openEnd
	summary := ""
	inner := src[openEnd:closeStart]

	// Locate optional leading <summary>...</summary> inside <details>.
	if relSumStart := skipLeadingSpaceAndComments(inner); relSumStart < len(inner) && hasTagPrefix(inner[relSumStart:], "summary") {
		absSumStart := openEnd + relSumStart
		absSumOpenEnd := findTagClose(src, absSumStart)
		if absSumOpenEnd > absSumStart {
			if absSumCloseStart, absSumCloseEnd := findMatchingCloseTag(src, absSumOpenEnd, "summary", 0); absSumCloseStart >= 0 {
				summary = strings.TrimSpace(stripHTMLTagsText(src[absSumOpenEnd:absSumCloseStart]))
				innerStart = absSumCloseEnd
			}
		}
	}

	bodyRaw := src[innerStart:closeStart]
	// 跳过开头空行并累计行偏移
	offsetLines := strings.Count(src[:innerStart], "\n")
	for len(bodyRaw) > 0 {
		nl := strings.IndexByte(bodyRaw, '\n')
		if nl < 0 {
			if strings.TrimSpace(bodyRaw) == "" {
				bodyRaw = ""
			}
			break
		}
		if strings.TrimSpace(bodyRaw[:nl]) != "" {
			break
		}
		bodyRaw = bodyRaw[nl+1:]
		offsetLines++
	}
	bodyRaw = strings.TrimRight(bodyRaw, " \t\r\n")

	return DetailsBlock{
		Open:           defaultOpen,
		Summary:        summary,
		BodyMarkdown:   bodyRaw,
		BodyLineOffset: offsetLines,
	}, true
}

// ExtractSanitizedSVGBlock extracts a standalone <svg>...</svg> block and strips
// active content (<script>, <foreignObject>, on* handlers, javascript: URLs).
func ExtractSanitizedSVGBlock(raw string) (string, bool) {
	src := RestoreBlankLines(raw)
	trimmed := strings.TrimSpace(src)
	if !hasTagPrefix(trimmed, "svg") {
		return "", false
	}
	openEnd := findTagClose(trimmed, 0)
	if openEnd < 0 {
		return "", false
	}
	_, closeEnd := findMatchingCloseTag(trimmed, openEnd, "svg", 0)
	if closeEnd < 0 || strings.TrimSpace(trimmed[closeEnd:]) != "" {
		return "", false
	}
	return sanitizeSVGMarkup(trimmed[:closeEnd]), true
}

func sanitizeSVGMarkup(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	skipDepth := 0
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return out.String()
		case html.CommentToken:
			continue
		case html.TextToken:
			if skipDepth == 0 {
				out.Write(z.Raw())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if tag == "script" || tag == "foreignobject" {
				if tt == html.StartTagToken {
					skipDepth++
				}
				continue
			}
			if skipDepth > 0 {
				if tt == html.StartTagToken {
					skipDepth++
				}
				continue
			}
			out.WriteByte('<')
			out.Write(tn)
			for hasAttr {
				k, v, more := z.TagAttr()
				hasAttr = more
				key := strings.ToLower(string(k))
				val := string(v)
				if strings.HasPrefix(key, "on") {
					continue
				}
				if (key == "href" || key == "xlink:href") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(val)), "javascript:") {
					continue
				}
				out.WriteByte(' ')
				out.Write(k)
				out.WriteString(`="`)
				out.WriteString(html.EscapeString(val))
				out.WriteByte('"')
			}
			if tt == html.SelfClosingTagToken {
				out.WriteString(" />")
			} else {
				out.WriteByte('>')
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			if tag == "script" || tag == "foreignobject" {
				continue
			}
			out.WriteString("</")
			out.Write(tn)
			out.WriteByte('>')
		}
	}
}

type HTMLTableAlign uint8

const (
	HTMLAlignDefault HTMLTableAlign = iota
	HTMLAlignLeft
	HTMLAlignCenter
	HTMLAlignRight
)

type HTMLTableCell struct {
	Header  bool
	Align   HTMLTableAlign
	ColSpan int
	RowSpan int
	Content string
}

type HTMLTableRow struct {
	Cells []HTMLTableCell
}

type HTMLTable struct {
	Rows []HTMLTableRow
}

// GridCell places one HTMLTableCell onto a resolved 2D grid with exact row/column indices.
type GridCell struct {
	Row     int
	Col     int
	RowSpan int
	ColSpan int
	Cell    HTMLTableCell
}

func ParseHTMLTable(raw string) (HTMLTable, bool) {
	src := RestoreBlankLines(raw)
	trimmed := strings.TrimSpace(src)
	if !hasTagPrefix(trimmed, "table") {
		return HTMLTable{}, false
	}

	z := html.NewTokenizer(strings.NewReader(trimmed))
	var (
		tbl          HTMLTable
		tableDepth   int
		sawTable     bool
		inRow        bool
		curRow       HTMLTableRow
		rowAlign     HTMLTableAlign
		sectionAlign HTMLTableAlign
		inCell       bool
		cellDepth    int
		curCell      HTMLTableCell
		cellBuf      strings.Builder
	)

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF && sawTable && len(tbl.Rows) > 0 {
				return tbl, true
			}
			return HTMLTable{}, false

		case html.CommentToken:
			continue

		case html.TextToken:
			if inCell {
				cellBuf.Write(z.Raw())
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			rawTok := string(z.Raw())
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			attrs := readHTMLAttrs(z, hasAttr)

			if inCell {
				cellBuf.WriteString(rawTok)
				if tt == html.StartTagToken && !isVoidHTMLTag(tag) {
					cellDepth++
				}
				continue
			}

			switch tag {
			case "table":
				tableDepth++
				sawTable = true
			case "thead", "tbody", "tfoot":
				if tableDepth == 1 {
					if a, ok := parseCellAlign(attrs["align"], attrs["style"]); ok {
						sectionAlign = a
					} else {
						sectionAlign = HTMLAlignDefault
					}
				}
			case "tr":
				if tableDepth == 1 {
					if inRow && len(curRow.Cells) > 0 {
						tbl.Rows = append(tbl.Rows, curRow)
					}
					inRow = true
					curRow = HTMLTableRow{}
					if a, ok := parseCellAlign(attrs["align"], attrs["style"]); ok {
						rowAlign = a
					} else {
						rowAlign = sectionAlign
					}
				}
			case "th", "td":
				if tableDepth == 1 {
					if !inRow {
						inRow = true
						curRow = HTMLTableRow{}
						rowAlign = sectionAlign
					}
					align := rowAlign
					if a, ok := parseCellAlign(attrs["align"], attrs["style"]); ok {
						align = a
					}
					curCell = HTMLTableCell{
						Header:  tag == "th",
						Align:   align,
						ColSpan: min(parseSpanAttr(attrs["colspan"]), 1000),
						RowSpan: parseSpanAttr(attrs["rowspan"]),
					}
					cellBuf.Reset()
					if tt == html.SelfClosingTagToken {
						curRow.Cells = append(curRow.Cells, curCell)
					} else {
						inCell = true
						cellDepth = 0
					}
				}
			}

		case html.EndTagToken:
			rawTok := string(z.Raw())
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))

			if inCell {
				if cellDepth == 0 && (tag == "th" || tag == "td" || tag == "tr" || tag == "table") {
					curCell.Content = strings.TrimSpace(cellBuf.String())
					curRow.Cells = append(curRow.Cells, curCell)
					inCell = false
					if tag == "tr" {
						if len(curRow.Cells) > 0 {
							tbl.Rows = append(tbl.Rows, curRow)
						}
						inRow = false
						curRow = HTMLTableRow{}
					} else if tag == "table" {
						if len(curRow.Cells) > 0 {
							tbl.Rows = append(tbl.Rows, curRow)
						}
						inRow = false
						tableDepth--
					}
					continue
				}
				cellBuf.WriteString(rawTok)
				if cellDepth > 0 && !isVoidHTMLTag(tag) {
					cellDepth--
				}
				continue
			}

			switch tag {
			case "table":
				if tableDepth == 1 && inRow && len(curRow.Cells) > 0 {
					tbl.Rows = append(tbl.Rows, curRow)
					inRow = false
					curRow = HTMLTableRow{}
				}
				if tableDepth > 0 {
					tableDepth--
				}
			case "thead", "tbody", "tfoot":
				if tableDepth == 1 {
					sectionAlign = HTMLAlignDefault
				}
			case "tr":
				if tableDepth == 1 && inRow {
					if len(curRow.Cells) > 0 {
						tbl.Rows = append(tbl.Rows, curRow)
					}
					inRow = false
					curRow = HTMLTableRow{}
				}
			}
		}
	}
}

// ResolveTableGrid 计算不重叠的表格单元格网格坐标。
func ResolveTableGrid(tbl HTMLTable) ([]GridCell, int, int) {
	numRows := len(tbl.Rows)
	if numRows == 0 {
		return nil, 0, 0
	}

	var occupiedUntil []int
	var cells []GridCell

	for r, row := range tbl.Rows {
		col := 0
		for _, cell := range row.Cells {
			cs := max(cell.ColSpan, 1)
			rs := min(max(cell.RowSpan, 1), numRows-r)
			// Find a contiguous run large enough for this cell's colspan.
			for k := col; k < min(col+cs, len(occupiedUntil)); k++ {
				if occupiedUntil[k] > r {
					col = k + 1
				}
			}
			end := col + cs
			if end > len(occupiedUntil) {
				occupiedUntil = append(occupiedUntil, make([]int, end-len(occupiedUntil))...)
			}
			for k := col; k < end; k++ {
				occupiedUntil[k] = r + rs
			}
			cells = append(cells, GridCell{
				Row:     r,
				Col:     col,
				RowSpan: rs,
				ColSpan: cs,
				Cell:    cell,
			})
			col = end
		}
	}
	return cells, numRows, len(occupiedUntil)
}

// RGBAColor represents an sRGB color parsed from CSS syntax.
type RGBAColor struct {
	R, G, B, A uint8
}

// InlineSpanStyle holds supported color attributes from an inline <span style="...">.
type InlineSpanStyle struct {
	HasColor bool
	Color    RGBAColor
	HasBg    bool
	Bg       RGBAColor
}

// InlineAnchor holds attributes from an inline <a href="..." title="...">.
type InlineAnchor struct {
	Href  string
	Title string
}

// HasRichInlineHTML reports whether blockIdx (Paragraph, Heading, or TableCell)
// contains inline HTML that mygo's default renderer leaves as raw text:
// colored <span>, inline <a>, or HTML comments.
func HasRichInlineHTML(d *parser.Document, blockIdx int) bool {
	in := d.Inlines(blockIdx)
	for i := range in {
		if in[i].Kind != parser.HTML {
			continue
		}
		raw := in[i].Text
		if IsHTMLComment(raw) {
			return true
		}
		if _, ok := ParseSpanOpenTag(raw); ok {
			return true
		}
		if _, ok := ParseAnchorOpenTag(raw); ok {
			return true
		}
	}
	return false
}

func IsHTMLComment(raw string) bool {
	s := strings.TrimSpace(raw)
	return strings.HasPrefix(s, "<!--") && strings.HasSuffix(s, "-->")
}

func IsClosingTag(raw, name string) bool {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "</") || !strings.HasSuffix(s, ">") {
		return false
	}
	inner := strings.TrimSpace(s[2 : len(s)-1])
	return strings.EqualFold(inner, name)
}

// ParseSpanOpenTag parses a <span ...> opening tag with color or background-color CSS style.
func ParseSpanOpenTag(raw string) (InlineSpanStyle, bool) {
	attrs, ok := parseStartTagAttrs(raw, "span")
	if !ok {
		return InlineSpanStyle{}, false
	}
	styleAttr := attrs["style"]
	if styleAttr == "" {
		return InlineSpanStyle{}, false
	}
	var out InlineSpanStyle
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, hasColon := strings.Cut(decl, ":")
		if !hasColon {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
		switch prop {
		case "color":
			if c, valid := ParseCSSColor(val); valid {
				out.HasColor = true
				out.Color = c
			}
		case "background-color", "background":
			if c, valid := ParseCSSColor(val); valid {
				out.HasBg = true
				out.Bg = c
			}
		}
	}
	return out, out.HasColor || out.HasBg
}

func ParseAnchorOpenTag(raw string) (InlineAnchor, bool) {
	attrs, ok := parseStartTagAttrs(raw, "a")
	if !ok {
		return InlineAnchor{}, false
	}
	href := strings.TrimSpace(attrs["href"])
	if href == "" {
		return InlineAnchor{}, false
	}
	return InlineAnchor{
		Href:  href,
		Title: attrs["title"],
	}, true
}

// ParseCSSColor parses hex (#rgb, #rgba, #rrggbb, #rrggbbaa), rgb()/rgba(),
// and standard W3C CSS named colors.
func ParseCSSColor(raw string) (RGBAColor, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return RGBAColor{}, false
	}
	if strings.HasPrefix(s, "#") {
		return parseHexColor(s[1:])
	}
	if strings.HasPrefix(s, "rgb(") && strings.HasSuffix(s, ")") {
		return parseRGBFunc(s[4 : len(s)-1])
	}
	if strings.HasPrefix(s, "rgba(") && strings.HasSuffix(s, ")") {
		return parseRGBFunc(s[5 : len(s)-1])
	}
	if s == "transparent" {
		return RGBAColor{0, 0, 0, 0}, true
	}
	if rgb, ok := cssNamedColors[s]; ok {
		return RGBAColor{
			R: uint8(rgb >> 16),
			G: uint8(rgb >> 8),
			B: uint8(rgb),
			A: 255,
		}, true
	}
	return RGBAColor{}, false
}

func parseHexColor(h string) (RGBAColor, bool) {
	switch len(h) {
	case 3, 4:
		r, ok1 := parseHexNibble(h[0])
		g, ok2 := parseHexNibble(h[1])
		b, ok3 := parseHexNibble(h[2])
		a := uint8(255)
		ok4 := true
		if len(h) == 4 {
			a, ok4 = parseHexNibble(h[3])
			a |= a << 4
		}
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return RGBAColor{}, false
		}
		return RGBAColor{R: r | (r << 4), G: g | (g << 4), B: b | (b << 4), A: a}, true
	case 6, 8:
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return RGBAColor{}, false
		}
		if len(h) == 6 {
			return RGBAColor{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true
		}
		return RGBAColor{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
	default:
		return RGBAColor{}, false
	}
}

func parseHexNibble(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	default:
		return 0, false
	}
}

func parseRGBFunc(args string) (RGBAColor, bool) {
	// Support both comma syntax rgb(255, 0, 0) / rgba(255, 0, 0, 0.5)
	// and CSS Color 4 space syntax rgb(255 0 0 / 0.5).
	cleaned := strings.ReplaceAll(args, "/", " ")
	cleaned = strings.ReplaceAll(cleaned, ",", " ")
	parts := strings.Fields(cleaned)
	if len(parts) != 3 && len(parts) != 4 {
		return RGBAColor{}, false
	}
	r, ok1 := parseRGBChannel(parts[0])
	g, ok2 := parseRGBChannel(parts[1])
	b, ok3 := parseRGBChannel(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return RGBAColor{}, false
	}
	a := uint8(255)
	if len(parts) == 4 {
		var ok4 bool
		a, ok4 = parseAlphaChannel(parts[3])
		if !ok4 {
			return RGBAColor{}, false
		}
	}
	return RGBAColor{R: r, G: g, B: b, A: a}, true
}

func parseRGBChannel(s string) (uint8, bool) {
	if strings.HasSuffix(s, "%") {
		f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		v := max(0.0, min(100.0, f)) * 2.55
		return uint8(v + 0.5), true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	v := max(0.0, min(255.0, f))
	return uint8(v + 0.5), true
}

func parseAlphaChannel(s string) (uint8, bool) {
	if strings.HasSuffix(s, "%") {
		f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		v := max(0.0, min(100.0, f)) * 2.55
		return uint8(v + 0.5), true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	v := max(0.0, min(1.0, f)) * 255.0
	return uint8(v + 0.5), true
}

func parseStartTagAttrs(raw, wantTag string) (map[string]string, bool) {
	z := html.NewTokenizer(strings.NewReader(strings.TrimSpace(raw)))
	tt := z.Next()
	if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
		return nil, false
	}
	tn, hasAttr := z.TagName()
	if !strings.EqualFold(string(tn), wantTag) {
		return nil, false
	}
	return readHTMLAttrs(z, hasAttr), true
}

func parseCellAlign(alignAttr, styleAttr string) (HTMLTableAlign, bool) {
	if a, ok := matchHTMLTableAlign(alignAttr); ok {
		return a, true
	}
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "text-align") {
			if a, ok := matchHTMLTableAlign(v); ok {
				return a, true
			}
		}
	}
	return HTMLAlignDefault, false
}

func matchHTMLTableAlign(v string) (HTMLTableAlign, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "left", "start":
		return HTMLAlignLeft, true
	case "center":
		return HTMLAlignCenter, true
	case "right", "end":
		return HTMLAlignRight, true
	default:
		return HTMLAlignDefault, false
	}
}

func parseSpanAttr(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func isVoidHTMLTag(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	default:
		return false
	}
}

func hasTagPrefix(s, tag string) bool {
	if len(s) < len(tag)+2 || s[0] != '<' {
		return false
	}
	if !strings.EqualFold(s[1:1+len(tag)], tag) {
		return false
	}
	next := s[1+len(tag)]
	return next == '>' || next == '/' || next == ' ' || next == '\t' || next == '\n' || next == '\r'
}

func findTagClose(s string, start int) int {
	var quote byte
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i + 1
		}
	}
	return -1
}

// findMatchingCloseTag 查找匹配的闭合标签，跳过嵌套标签与围栏代码。
func findMatchingCloseTag(s string, afterOpen int, tag string, quoteDepth int) (closeStart, closeEnd int) {
	depth := 1
	var fenceChar byte
	fenceLen := 0

	i := afterOpen
	for i < len(s) {
		// 跟踪围栏代码，避免匹配 ```html 内的 </details>
		if i == afterOpen || s[i-1] == '\n' {
			lineEnd := strings.IndexByte(s[i:], '\n')
			var line string
			if lineEnd < 0 {
				line = s[i:]
			} else {
				line = s[i : i+lineEnd]
			}
			line = stripContainerPrefix(line, quoteDepth, len(line))
			trimmed := strings.TrimRight(line, "\r")
			if fenceLen > 0 {
				if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
					fenceChar, fenceLen = 0, 0
				}
				if lineEnd < 0 {
					return -1, -1
				}
				i += lineEnd + 1
				continue
			}
			if ch, n, ok := openingFencePrefix(trimmed); ok {
				fenceChar, fenceLen = ch, n
				if lineEnd < 0 {
					return -1, -1
				}
				i += lineEnd + 1
				continue
			}
		}

		if tag == "details" && s[i] == '`' {
			if end := scanCodeSpanEnd(s, i); end > i {
				i = end
				continue
			}
			i += countRun(s, i, '`')
			continue
		}
		if s[i] != '<' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
		}
		if hasTagPrefix(s[i:], tag) {
			if end := findTagClose(s, i); end > i {
				depth++
				i = end
				continue
			}
		}
		if len(s[i:]) >= len(tag)+3 && s[i+1] == '/' && strings.EqualFold(s[i+2:i+2+len(tag)], tag) {
			end := findTagClose(s, i)
			if end > i && strings.TrimSpace(s[i+2+len(tag):end-1]) == "" {
				depth--
				if depth == 0 {
					return i, end
				}
				i = end
				continue
			}
		}
		i++
	}
	return -1, -1
}

func skipLeadingSpaceAndComments(s string) int {
	i := 0
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
		}
		break
	}
	return i
}

func stripHTMLTagsText(raw string) string {
	z := html.NewTokenizer(strings.NewReader(raw))
	var out strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out.String()
		case html.TextToken:
			out.Write(z.Text())
		}
	}
}

// Standard W3C CSS named colors (0xRRGGBB).
var cssNamedColors = map[string]uint32{
	"aliceblue": 0xF0F8FF, "antiquewhite": 0xFAEBD7, "aqua": 0x00FFFF, "aquamarine": 0x7FFFD4,
	"azure": 0xF0FFFF, "beige": 0xF5F5DC, "bisque": 0xFFE4C4, "black": 0x000000,
	"blanchedalmond": 0xFFEBCD, "blue": 0x0000FF, "blueviolet": 0x8A2BE2, "brown": 0xA52A2A,
	"burlywood": 0xDEB887, "cadetblue": 0x5F9EA0, "chartreuse": 0x7FFF00, "chocolate": 0xD2691E,
	"coral": 0xFF7F50, "cornflowerblue": 0x6495ED, "cornsilk": 0xFFF8DC, "crimson": 0xDC143C,
	"cyan": 0x00FFFF, "darkblue": 0x00008B, "darkcyan": 0x008B8B, "darkgoldenrod": 0xB8860B,
	"darkgray": 0xA9A9A9, "darkgreen": 0x006400, "darkgrey": 0xA9A9A9, "darkkhaki": 0xBDB76B,
	"darkmagenta": 0x8B008B, "darkolivegreen": 0x556B2F, "darkorange": 0xFF8C00, "darkorchid": 0x9932CC,
	"darkred": 0x8B0000, "darksalmon": 0xE9967A, "darkseagreen": 0x8FBC8F, "darkslateblue": 0x483D8B,
	"darkslategray": 0x2F4F4F, "darkslategrey": 0x2F4F4F, "darkturquoise": 0x00CED1, "darkviolet": 0x9400D3,
	"deeppink": 0xFF1493, "deepskyblue": 0x00BFFF, "dimgray": 0x696969, "dimgrey": 0x696969,
	"dodgerblue": 0x1E90FF, "firebrick": 0xB22222, "floralwhite": 0xFFFAF0, "forestgreen": 0x228B22,
	"fuchsia": 0xFF00FF, "gainsboro": 0xDCDCDC, "ghostwhite": 0xF8F8FF, "gold": 0xFFD700,
	"goldenrod": 0xDAA520, "gray": 0x808080, "green": 0x008000, "greenyellow": 0xADFF2F,
	"grey": 0x808080, "honeydew": 0xF0FFF0, "hotpink": 0xFF69B4, "indianred": 0xCD5C5C,
	"indigo": 0x4B0082, "ivory": 0xFFFFF0, "khaki": 0xF0E68C, "lavender": 0xE6E6FA,
	"lavenderblush": 0xFFF0F5, "lawngreen": 0x7CFC00, "lemonchiffon": 0xFFFACD, "lightblue": 0xADD8E6,
	"lightcoral": 0xF08080, "lightcyan": 0xE0FFFF, "lightgoldenrodyellow": 0xFAFAD2, "lightgray": 0xD3D3D3,
	"lightgreen": 0x90EE90, "lightgrey": 0xD3D3D3, "lightpink": 0xFFB6C1, "lightsalmon": 0xFFA07A,
	"lightseagreen": 0x20B2AA, "lightskyblue": 0x87CEFA, "lightslategray": 0x778899, "lightslategrey": 0x778899,
	"lightsteelblue": 0xB0C4DE, "lightyellow": 0xFFFFE0, "lime": 0x00FF00, "limegreen": 0x32CD32,
	"linen": 0xFAF0E6, "magenta": 0xFF00FF, "maroon": 0x800000, "mediumaquamarine": 0x66CDAA,
	"mediumblue": 0x0000CD, "mediumorchid": 0xBA55D3, "mediumpurple": 0x9370DB, "mediumseagreen": 0x3CB371,
	"mediumslateblue": 0x7B68EE, "mediumspringgreen": 0x00FA9A, "mediumturquoise": 0x48D1CC, "mediumvioletred": 0xC71585,
	"midnightblue": 0x191970, "mintcream": 0xF5FFFA, "mistyrose": 0xFFE4E1, "moccasin": 0xFFE4B5,
	"navajowhite": 0xFFDEAD, "navy": 0x000080, "oldlace": 0xFDF5E6, "olive": 0x808000,
	"olivedrab": 0x6B8E23, "orange": 0xFFA500, "orangered": 0xFF4500, "orchid": 0xDA70D6,
	"palegoldenrod": 0xEEE8AA, "palegreen": 0x98FB98, "paleturquoise": 0xAFEEEE, "palevioletred": 0xDB7093,
	"papayawhip": 0xFFEFD5, "peachpuff": 0xFFDAB9, "peru": 0xCD853F, "pink": 0xFFC0CB,
	"plum": 0xDDA0DD, "powderblue": 0xB0E0E6, "purple": 0x800080, "rebeccapurple": 0x663399,
	"red": 0xFF0000, "rosybrown": 0xBC8F8F, "royalblue": 0x4169E1, "saddlebrown": 0x8B4513,
	"salmon": 0xFA8072, "sandybrown": 0xF4A460, "seagreen": 0x2E8B57, "seashell": 0xFFF5EE,
	"sienna": 0xA0522D, "silver": 0xC0C0C0, "skyblue": 0x87CEEB, "slateblue": 0x6A5ACD,
	"slategray": 0x708090, "slategrey": 0x708090, "snow": 0xFFFAFA, "springgreen": 0x00FF7F,
	"steelblue": 0x4682B4, "tan": 0xD2B48C, "teal": 0x008080, "thistle": 0xD8BFD8,
	"tomato": 0xFF6347, "turquoise": 0x40E0D0, "violet": 0xEE82EE, "wheat": 0xF5DEB3,
	"white": 0xFFFFFF, "whitesmoke": 0xF5F5F5, "yellow": 0xFFFF00, "yellowgreen": 0x9ACD32,
}
