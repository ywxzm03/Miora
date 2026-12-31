package markdown

import (
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// ImageAlign specifies horizontal alignment for an image block.
type ImageAlign uint8

const (
	ImageAlignStart ImageAlign = iota
	ImageAlignCenter
	ImageAlignEnd
)

// ImageItem describes a single image extracted from Markdown or HTML block syntax.
type ImageItem struct {
	Src       string
	Alt       string
	Title     string
	Link      string
	LinkTitle string
	LinkStart int // Markdown link wrapper source range, zero when not wrapped
	LinkEnd   int
	Width     float32 // explicit DIP width (> 0 when set)
	Height    float32 // explicit DIP height (> 0 when set)
	WidthPct  float32 // percentage width in (0, 100] when set
	Zoom      float32 // CSS zoom multiplier (e.g. 0.5 for 50%) when set
	Start     int     // source byte range, including the image syntax
	End       int
}

// ImageBlock is a standalone Markdown or HTML block composed solely of images (optionally wrapped in links).
type ImageBlock struct {
	Items          []ImageItem
	Align          ImageAlign
	AlignAttrStart int // trailing {align=...} attribute source range, zero when absent
	AlignAttrEnd   int
	HTMLStart      int // HTML image block source range, zero when not an HTML block
	HTMLEnd        int
	Inline         bool // true when multiple images appear on the same line (e.g. badge rows)
}

// ExtractImageBlock 提取仅由图片组成的段落或 HTML 块。
func ExtractImageBlock(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	b := d.Block(blockIdx)
	switch b.Kind {
	case parser.HTMLBlock:
		return extractHTMLImages(d, blockIdx)
	case parser.Paragraph:
		return extractParagraphImages(d, blockIdx)
	default:
		return ImageBlock{}, false
	}
}

func extractParagraphImages(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	b := d.Block(blockIdx)
	src := d.Source()
	if b.Start >= b.End || b.End > len(src) {
		return ImageBlock{}, false
	}
	// 无图片标记或 HTML 标签的普通段落直接短路，避免触发昂贵的行内 AST 展开
	seg := src[b.Start:b.End]
	if strings.IndexByte(seg, '!') < 0 && strings.IndexByte(seg, '<') < 0 {
		return ImageBlock{}, false
	}
	in := d.Inlines(blockIdx)
	if len(in) == 0 {
		return ImageBlock{}, false
	}

	// 快速判断段落是否只含内联 HTML 与空白
	hasHTML := false
	onlyHTML := true
	for k := 0; k < len(in); k = in[k].Next {
		switch in[k].Kind {
		case parser.HTML:
			hasHTML = true
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(in[k].Text) != "" {
				onlyHTML = false
			}
		default:
			onlyHTML = false
		}
		if !onlyHTML {
			break
		}
	}
	if hasHTML && onlyHTML {
		return extractHTMLImages(d, blockIdx)
	}

	var items []ImageItem
	sawBreak := false
	align := ImageAlignStart
	alignStart, alignEnd := 0, 0
	contentEnd := 0
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending || alignStart > 0 || strings.TrimSpace(n.Dest) == "" {
				return ImageBlock{}, false
			}
			items = append(items, ImageItem{
				Src:   n.Dest,
				Alt:   parser.PlainText(in[k+1 : n.Next]),
				Title: n.Title,
				Start: n.Start,
				End:   n.End,
			})
			contentEnd = n.End
		case parser.Link:
			if n.Pending || alignStart > 0 {
				return ImageBlock{}, false
			}
			linkImgs, ok := extractLinkImages(in, k+1, n.Next, n.Dest, n.Title, n.Start, n.End)
			if !ok {
				return ImageBlock{}, false
			}
			items = append(items, linkImgs...)
			contentEnd = n.End
		case parser.SoftBreak, parser.LineBreak:
			if len(items) > 0 {
				sawBreak = true
			}
		case parser.Text:
			if strings.TrimSpace(n.Text) == "" {
				continue
			}
			if alignStart > 0 || len(items) == 0 {
				return ImageBlock{}, false
			}
			start, end, a, ok := imageAlignAttrAt(n, src, contentEnd)
			if !ok {
				return ImageBlock{}, false
			}
			align, alignStart, alignEnd = a, start, end
		default:
			return ImageBlock{}, false
		}
	}
	if len(items) == 0 {
		return ImageBlock{}, false
	}
	return ImageBlock{
		Items:          items,
		Align:          align,
		AlignAttrStart: alignStart,
		AlignAttrEnd:   alignEnd,
		Inline:         len(items) > 1 && !sawBreak,
	}, true
}

// ExtractLeadingImageBlock 提取段落开头独占若干行的图片，返回最后一张图片源码的结束位置
func ExtractLeadingImageBlock(d *parser.Document, blockIdx int) (ImageBlock, int, bool) {
	b := d.Block(blockIdx)
	if b.Kind != parser.Paragraph {
		return ImageBlock{}, 0, false
	}
	src := d.Source()
	if b.Start >= b.End || b.End > len(src) || strings.IndexByte(src[b.Start:b.End], '!') < 0 {
		return ImageBlock{}, 0, false
	}
	in := d.Inlines(blockIdx)
	if len(in) == 0 {
		return ImageBlock{}, 0, false
	}
	var items []ImageItem
	lineBreak, sawBreak := false, false
	align := ImageAlignStart
	alignStart, alignEnd := 0, 0
	end, contentEnd := 0, 0
	finish := func() (ImageBlock, int, bool) {
		return ImageBlock{
			Items:          items,
			Align:          align,
			AlignAttrStart: alignStart,
			AlignAttrEnd:   alignEnd,
			Inline:         len(items) > 1 && !sawBreak,
		}, end, true
	}
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending || alignStart > 0 || strings.TrimSpace(n.Dest) == "" {
				return ImageBlock{}, 0, false
			}
			if lineBreak {
				sawBreak = true
			}
			items = append(items, ImageItem{
				Src:   n.Dest,
				Alt:   parser.PlainText(in[k+1 : n.Next]),
				Title: n.Title,
				Start: n.Start,
				End:   n.End,
			})
			lineBreak = false
			end = n.End
			contentEnd = n.End
		case parser.Link:
			if n.Pending || alignStart > 0 {
				return ImageBlock{}, 0, false
			}
			linkImgs, ok := extractLinkImages(in, k+1, n.Next, n.Dest, n.Title, n.Start, n.End)
			if !ok {
				return ImageBlock{}, 0, false
			}
			if lineBreak {
				sawBreak = true
			}
			items = append(items, linkImgs...)
			lineBreak = false
			end = n.End
			contentEnd = n.End
		case parser.SoftBreak, parser.LineBreak:
			if len(items) == 0 {
				return ImageBlock{}, 0, false
			}
			lineBreak = true
		case parser.Text:
			if strings.TrimSpace(n.Text) == "" {
				continue
			}
			if alignStart == 0 && len(items) > 0 && !lineBreak {
				start, attrEnd, a, ok := imageAlignAttrAt(n, src, contentEnd)
				if !ok {
					return ImageBlock{}, 0, false
				}
				align, alignStart, alignEnd = a, start, attrEnd
				end = attrEnd
				continue
			}
			if lineBreak && len(items) > 0 {
				return finish()
			}
			return ImageBlock{}, 0, false
		default:
			if lineBreak && len(items) > 0 {
				return finish()
			}
			return ImageBlock{}, 0, false
		}
	}
	return ImageBlock{}, 0, false
}

// imageAlignAttrAt 解析紧跟在图片内容之后的 Miora 对齐属性
func imageAlignAttrAt(n *parser.Inline, src string, contentEnd int) (start, end int, align ImageAlign, ok bool) {
	if n.Kind != parser.Text || contentEnd < 0 || contentEnd > n.Start || n.Start > len(src) || n.End > len(src) {
		return 0, 0, 0, false
	}
	gap := src[contentEnd:n.Start]
	if strings.ContainsAny(gap, "\r\n") {
		return 0, 0, 0, false
	}
	for i := 0; i < len(gap); i++ {
		if gap[i] != ' ' && gap[i] != '\t' {
			return 0, 0, 0, false
		}
	}
	text := n.Text
	lead := len(text) - len(strings.TrimLeft(text, " \t"))
	trimmed := strings.TrimRight(text, " \t")
	if lead >= len(trimmed) {
		return 0, 0, 0, false
	}
	a, ok := parseImageAlignAttr(trimmed[lead:])
	if !ok {
		return 0, 0, 0, false
	}
	return n.Start + lead, n.Start + len(trimmed), a, true
}

func parseImageAlignAttr(text string) (ImageAlign, bool) {
	s := strings.TrimSpace(text)
	if len(s) < 3 || s[0] != '{' || s[len(s)-1] != '}' {
		return ImageAlignStart, false
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	eq := strings.IndexByte(inner, '=')
	if eq < 0 {
		return ImageAlignStart, false
	}
	if !strings.EqualFold(strings.TrimSpace(inner[:eq]), "align") {
		return ImageAlignStart, false
	}
	value := strings.TrimSpace(inner[eq+1:])
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	return matchAlignValue(value)
}

func extractLinkImages(in []parser.Inline, from, to int, href, linkTitle string, linkStart, linkEnd int) ([]ImageItem, bool) {
	var items []ImageItem
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Image:
			if n.Pending {
				return nil, false
			}
			title := n.Title
			if title == "" {
				title = linkTitle
			}
			items = append(items, ImageItem{
				Src:       n.Dest,
				Alt:       parser.PlainText(in[k+1 : n.Next]),
				Title:     title,
				Link:      href,
				LinkTitle: linkTitle,
				LinkStart: linkStart,
				LinkEnd:   linkEnd,
				Start:     n.Start,
				End:       n.End,
			})
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return items, len(items) > 0
}

func extractHTMLImages(d *parser.Document, blockIdx int) (ImageBlock, bool) {
	raw := d.Lines(blockIdx)
	block, ok := parseHTMLImageBlock(raw)
	if !ok {
		return block, false
	}
	b := d.Block(blockIdx)
	src := d.Source()
	block.HTMLStart, block.HTMLEnd = b.Start, b.End
	for block.HTMLEnd > block.HTMLStart && (src[block.HTMLEnd-1] == '\n' || src[block.HTMLEnd-1] == '\r') {
		block.HTMLEnd--
	}
	remaining := src[b.Start:b.End]
	offset := b.Start
	for i := range block.Items {
		item := &block.Items[i]
		tag := raw[item.Start:item.End]
		at := strings.Index(remaining, tag)
		item.Start, item.End = 0, 0
		if at >= 0 {
			item.Start, item.End = offset+at, offset+at+len(tag)
			offset = item.End
			remaining = remaining[at+len(tag):]
		}
	}
	return block, true
}

func parseHTMLImageBlock(raw string) (ImageBlock, bool) {
	z := html.NewTokenizer(strings.NewReader(raw))
	var (
		block     ImageBlock
		alignSet  bool
		linkStack []string
		sawBreak  bool
		offset    int
	)

	for {
		tt := z.Next()
		start := offset
		offset += len(z.Raw())
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF && len(block.Items) > 0 {
				block.Inline = len(block.Items) > 1 && !sawBreak
				return block, true
			}
			return ImageBlock{}, false
		case html.CommentToken:
			continue
		case html.TextToken:
			if strings.TrimSpace(string(z.Text())) != "" {
				return ImageBlock{}, false
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			if !isAllowedImageWrapperTag(tag) {
				return ImageBlock{}, false
			}
			if tag == "a" && len(linkStack) > 0 {
				linkStack = linkStack[:len(linkStack)-1]
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if !isAllowedImageWrapperTag(tag) {
				return ImageBlock{}, false
			}
			attrs := readHTMLAttrs(z, hasAttr)
			switch tag {
			case "center":
				if !alignSet {
					block.Align = ImageAlignCenter
					alignSet = true
				}
			case "p", "div", "figure":
				if !alignSet {
					if a, ok := parseHTMLAlign(attrs["align"], attrs["style"]); ok {
						block.Align = a
						alignSet = true
					}
				}
			case "br":
				if len(block.Items) > 0 {
					sawBreak = true
				}
			case "a":
				if tt == html.StartTagToken {
					linkStack = append(linkStack, strings.TrimSpace(attrs["href"]))
				}
			case "img":
				src := strings.TrimSpace(attrs["src"])
				if src == "" {
					return ImageBlock{}, false
				}
				if len(block.Items) == 0 {
					if a, ok := parseHTMLImageAlign(attrs); ok {
						block.Align = a
						alignSet = true
					}
				}
				item := ImageItem{
					Src:   src,
					Alt:   attrs["alt"],
					Title: attrs["title"],
					Start: start,
					End:   offset,
				}
				if len(linkStack) > 0 {
					item.Link = linkStack[len(linkStack)-1]
				}
				applyImageSizing(&item, attrs["width"], attrs["height"], attrs["style"])
				block.Items = append(block.Items, item)
			}
		}
	}
}

func isAllowedImageWrapperTag(tag string) bool {
	switch tag {
	case "img", "a", "p", "div", "center", "figure", "picture", "source", "span", "br":
		return true
	default:
		return false
	}
}

func readHTMLAttrs(z *html.Tokenizer, hasAttr bool) map[string]string {
	if !hasAttr {
		return nil
	}
	attrs := make(map[string]string, 4)
	for hasAttr {
		var k, v []byte
		k, v, hasAttr = z.TagAttr()
		attrs[strings.ToLower(string(k))] = string(v)
	}
	return attrs
}

func parseHTMLAlign(alignAttr, styleAttr string) (ImageAlign, bool) {
	if a, ok := matchAlignValue(alignAttr); ok {
		return a, true
	}
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "text-align") {
			if a, ok := matchAlignValue(v); ok {
				return a, true
			}
		}
	}
	return ImageAlignStart, false
}

func parseHTMLImageAlign(attrs map[string]string) (ImageAlign, bool) {
	if a, ok := matchAlignValue(attrs["align"]); ok {
		return a, true
	}
	if a, explicit, _ := imageStyleAlign(attrs["style"]); explicit {
		return a, true
	}
	return ImageAlignStart, false
}

type imageCSSDecl struct {
	name                 string
	value                string
	valueStart, valueEnd int
	declStart, declEnd   int
}

func parseImageCSS(style string) []imageCSSDecl {
	var decls []imageCSSDecl
	for start := 0; start < len(style); {
		end, quote, depth := start, byte(0), 0
		for end < len(style) {
			ch := style[end]
			if quote != 0 {
				if ch == quote && (end == 0 || style[end-1] != '\\') {
					quote = 0
				}
			} else {
				switch ch {
				case '"', '\'':
					quote = ch
				case '(':
					depth++
				case ')':
					if depth > 0 {
						depth--
					}
				case ';':
					if depth == 0 {
						goto declaration
					}
				}
			}
			end++
		}
	declaration:
		segEnd := end
		if segEnd < len(style) && style[segEnd] == ';' {
			segEnd++
		}
		colon, quote, depth := -1, byte(0), 0
		for i := start; i < end; i++ {
			ch := style[i]
			if quote != 0 {
				if ch == quote && (i == start || style[i-1] != '\\') {
					quote = 0
				}
				continue
			}
			switch ch {
			case '"', '\'':
				quote = ch
			case '(':
				depth++
			case ')':
				if depth > 0 {
					depth--
				}
			case ':':
				if depth == 0 {
					colon = i
				}
			}
			if colon >= 0 {
				break
			}
		}
		if colon >= 0 {
			name := strings.ToLower(strings.TrimSpace(style[start:colon]))
			valueStart := colon + 1
			for valueStart < end && isHTMLSpace(style[valueStart]) {
				valueStart++
			}
			valueEnd := end
			for valueEnd > valueStart && isHTMLSpace(style[valueEnd-1]) {
				valueEnd--
			}
			if name != "" {
				decls = append(decls, imageCSSDecl{
					name:       name,
					value:      style[valueStart:valueEnd],
					valueStart: valueStart,
					valueEnd:   valueEnd,
					declStart:  start,
					declEnd:    segEnd,
				})
			}
		}
		start = segEnd
	}
	return decls
}

func splitCSSValueTokens(value string) []string {
	var tokens []string
	start, depth := -1, 0
	quote := byte(0)
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if quote != 0 {
			if ch == quote && (i == 0 || value[i-1] != '\\') {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			if start < 0 {
				start = i
			}
			continue
		}
		if ch == '(' {
			depth++
			if start < 0 {
				start = i
			}
			continue
		}
		if ch == ')' && depth > 0 {
			depth--
			continue
		}
		if isHTMLSpace(ch) && depth == 0 {
			if start >= 0 {
				tokens = append(tokens, value[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		tokens = append(tokens, value[start:])
	}
	return tokens
}

func expandImageMargin(value string) (left, right string, ok bool) {
	tokens := splitCSSValueTokens(value)
	switch len(tokens) {
	case 1:
		return tokens[0], tokens[0], true
	case 2, 3:
		return tokens[1], tokens[1], true
	case 4:
		return tokens[3], tokens[1], true
	default:
		return "", "", false
	}
}

func imageStyleAlign(style string) (align ImageAlign, explicit, block bool) {
	var float, marginLeft, marginRight string
	hasMargin := false
	for _, decl := range parseImageCSS(style) {
		value := strings.ToLower(strings.TrimSpace(decl.value))
		switch decl.name {
		case "display":
			block = isBlockImageDisplay(value)
		case "float":
			float = value
		case "margin":
			if left, right, ok := expandImageMargin(value); ok {
				marginLeft, marginRight = strings.ToLower(left), strings.ToLower(right)
				hasMargin = true
			}
		case "margin-left":
			marginLeft = value
			hasMargin = true
		case "margin-right":
			marginRight = value
			hasMargin = true
		}
	}
	switch float {
	case "right":
		return ImageAlignEnd, true, block
	case "left":
		return ImageAlignStart, true, block
	}
	if !block || !hasMargin {
		return ImageAlignStart, false, block
	}
	switch {
	case marginLeft == "auto" && marginRight == "auto":
		return ImageAlignCenter, true, block
	case marginLeft == "auto":
		return ImageAlignEnd, true, block
	default:
		return ImageAlignStart, true, block
	}
}

func isBlockImageDisplay(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "block", "flex", "grid":
		return true
	default:
		return false
	}
}

func matchAlignValue(v string) (ImageAlign, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "center":
		return ImageAlignCenter, true
	case "right", "end":
		return ImageAlignEnd, true
	case "left", "start":
		return ImageAlignStart, true
	default:
		return ImageAlignStart, false
	}
}

func applyImageSizing(item *ImageItem, widthAttr, heightAttr, styleAttr string) {
	if px, pct := parseDimension(widthAttr); px > 0 {
		item.Width = px
	} else if pct > 0 {
		item.WidthPct = pct
	}
	if px, _ := parseDimension(heightAttr); px > 0 {
		item.Height = px
	}
	for decl := range strings.SplitSeq(styleAttr, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		val := strings.TrimSpace(v)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "width":
			if px, pct := parseDimension(val); px > 0 || pct > 0 || strings.EqualFold(val, "auto") {
				item.Width, item.WidthPct = px, pct
			}
		case "height":
			if px, _ := parseDimension(val); px > 0 || strings.EqualFold(val, "auto") {
				item.Height = px
			}
		case "zoom":
			if z := parseZoom(val); z > 0 {
				item.Zoom = z
			}
		}
	}
}

func parseDimension(raw string) (px float32, pct float32) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, 0
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 32)
		if err == nil && v > 0 && v <= 100 {
			return 0, float32(v)
		}
		return 0, 0
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, "px"))
	v, err := strconv.ParseFloat(s, 32)
	if err == nil && v > 0 {
		return float32(v), 0
	}
	return 0, 0
}

func parseZoom(raw string) float32 {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 32)
		if err == nil && v > 0 {
			return float32(v / 100.0)
		}
		return 0
	}
	v, err := strconv.ParseFloat(s, 32)
	if err == nil && v > 0 {
		return float32(v)
	}
	return 0
}
