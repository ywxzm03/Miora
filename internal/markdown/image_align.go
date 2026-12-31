package markdown

import (
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// ImageEdit replaces a source range when an image's presentation changes.
type ImageEdit struct {
	Start int
	End   int
	Text  string
}

// RewriteImageAlign 修改图片对齐：Markdown 图片写入 Miora 属性，HTML 图片修改 HTML/CSS
func RewriteImageAlign(src string, blk ImageBlock, align ImageAlign) ([]ImageEdit, bool) {
	if align != ImageAlignStart && align != ImageAlignCenter && align != ImageAlignEnd || len(blk.Items) == 0 {
		return nil, false
	}
	first := blk.Items[0]
	if first.Start < 0 || first.End > len(src) || first.Start >= first.End {
		return nil, false
	}
	markup := strings.ToLower(strings.TrimSpace(src[first.Start:first.End]))
	var (
		edits []ImageEdit
		ok    bool
	)
	if strings.HasPrefix(markup, "<img") {
		edits, ok = rewriteHTMLImageAlign(src, blk, align)
	} else {
		edits, ok = rewriteMarkdownImageAlign(src, blk, align)
	}
	if !ok {
		return nil, false
	}
	merged, ok := mergeImageEdits(src, edits)
	if !ok || src[merged.Start:merged.End] == merged.Text {
		return nil, false
	}
	return []ImageEdit{merged}, true
}

func rewriteMarkdownImageAlign(src string, blk ImageBlock, align ImageAlign) ([]ImageEdit, bool) {
	last := blk.Items[len(blk.Items)-1]
	contentEnd := last.End
	if last.Link != "" && last.LinkStart < last.LinkEnd && last.LinkEnd <= len(src) {
		contentEnd = last.LinkEnd
	}
	if contentEnd <= 0 || contentEnd > len(src) {
		return nil, false
	}
	attrStart, attrEnd := blk.AlignAttrStart, blk.AlignAttrEnd
	hasAttr := attrStart > 0 && attrEnd > attrStart && attrEnd <= len(src)
	if align == ImageAlignStart {
		if !hasAttr {
			return nil, false
		}
		start := attrStart
		for start > contentEnd && (src[start-1] == ' ' || src[start-1] == '\t') {
			start--
		}
		return []ImageEdit{{Start: start, End: attrEnd}}, true
	}
	value := "center"
	if align == ImageAlignEnd {
		value = "right"
	}
	text := "{align=" + value + "}"
	if hasAttr {
		return []ImageEdit{{Start: attrStart, End: attrEnd, Text: text}}, true
	}
	return []ImageEdit{{Start: contentEnd, End: contentEnd, Text: text}}, true
}

type htmlStartAttr struct {
	name                 string
	nameStart, nameEnd   int
	valueStart, valueEnd int
	quote                byte
	hasValue             bool
}

type htmlWrapTag struct {
	tag        string
	start, end int
	align      ImageAlign
	hasAlign   bool
}

type htmlImageWrapper struct {
	htmlWrapTag
	closingStart int
	closingEnd   int
}

func rewriteHTMLImageAlign(src string, blk ImageBlock, align ImageAlign) ([]ImageEdit, bool) {
	start, end, ok := htmlImageBlockBounds(src, blk)
	if !ok {
		return nil, false
	}
	raw := src[start:end]
	var (
		cssAligned bool
		cssEdits   []ImageEdit
	)
	for _, image := range scanHTMLImages(raw) {
		_, explicit, _ := imageStyleAlign(image.attrs["style"])
		_, hasAlignAttr := matchAlignValue(image.attrs["align"])
		if explicit || hasAlignAttr {
			cssAligned = true
		}
		updated, changed := rewriteHTMLImageTagAlign(raw[image.start:image.end], align)
		if changed {
			cssEdits = append(cssEdits, ImageEdit{
				Start: start + image.start,
				End:   start + image.end,
				Text:  updated,
			})
		}
	}
	first, aligned := scanHTMLImageWrappers(raw)
	target := aligned
	if target == nil {
		target = first
	}
	if target == nil {
		if cssAligned || len(cssEdits) > 0 {
			return cssEdits, len(cssEdits) > 0
		}
		if align == ImageAlignStart {
			return nil, false
		}
		open := `<p align="` + imageAlignValue(align) + `">`
		return []ImageEdit{
			{Start: start, End: start, Text: open},
			{Start: end, End: end, Text: "</p>"},
		}, true
	}
	appendCSS := func(edits []ImageEdit) []ImageEdit {
		return append(edits, cssEdits...)
	}
	if target.tag == "center" {
		if align == ImageAlignCenter {
			return cssEdits, len(cssEdits) > 0
		}
		open, ok := renameHTMLStartTag(raw[target.start:target.end], "div")
		if !ok {
			return nil, false
		}
		open, ok = setHTMLStartTagAlign(open, align, true)
		if !ok {
			return nil, false
		}
		edits := []ImageEdit{{Start: start + target.start, End: start + target.end, Text: open}}
		if target.closingStart > 0 && target.closingEnd > target.closingStart {
			edits = append(edits, ImageEdit{
				Start: start + target.closingStart,
				End:   start + target.closingEnd,
				Text:  "</div>",
			})
		} else {
			edits = append(edits, ImageEdit{Start: end, End: end, Text: "</div>"})
		}
		return appendCSS(edits), true
	}
	open := raw[target.start:target.end]
	updated, changed := setHTMLStartTagAlign(open, align, align != ImageAlignStart)
	if !changed || updated == open {
		return cssEdits, len(cssEdits) > 0
	}
	return appendCSS([]ImageEdit{{Start: start + target.start, End: start + target.end, Text: updated}}), true
}

type htmlImageTag struct {
	start, end int
	attrs      map[string]string
}

func scanHTMLImages(raw string) []htmlImageTag {
	z := html.NewTokenizer(strings.NewReader(raw))
	offset := 0
	var images []htmlImageTag
	for {
		tt := z.Next()
		start := offset
		offset += len(z.Raw())
		switch tt {
		case html.ErrorToken:
			return images
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			if !strings.EqualFold(string(tn), "img") {
				continue
			}
			images = append(images, htmlImageTag{
				start: start,
				end:   offset,
				attrs: readHTMLAttrs(z, hasAttr),
			})
		}
	}
}

func rewriteHTMLImageTagAlign(tag string, align ImageAlign) (string, bool) {
	_, _, attrs, _, _, ok := scanHTMLStartTag(tag)
	if !ok {
		return tag, false
	}
	var edits []ImageEdit
	value := imageAlignValue(align)
	for _, attr := range attrs {
		switch strings.ToLower(attr.name) {
		case "align":
			if !attr.hasValue {
				edits = append(edits, ImageEdit{Start: attr.nameEnd, End: attr.nameEnd, Text: `="` + value + `"`})
			} else if !strings.EqualFold(tag[attr.valueStart:attr.valueEnd], value) {
				edits = append(edits, ImageEdit{Start: attr.valueStart, End: attr.valueEnd, Text: value})
			}
		case "style":
			if !attr.hasValue {
				continue
			}
			style := tag[attr.valueStart:attr.valueEnd]
			updated, changed := updateImageStyleAlign(style, align)
			if !changed {
				continue
			}
			text := updated
			if attr.quote == 0 {
				text = `"` + strings.ReplaceAll(updated, `"`, "&quot;") + `"`
			}
			edits = append(edits, ImageEdit{Start: attr.valueStart, End: attr.valueEnd, Text: text})
		}
	}
	if len(edits) == 0 {
		return tag, false
	}
	updated := applyImageEdits(tag, edits)
	return updated, updated != tag
}

func updateImageStyleAlign(style string, align ImageAlign) (string, bool) {
	if align != ImageAlignStart && align != ImageAlignCenter && align != ImageAlignEnd {
		return style, false
	}
	decls := parseImageCSS(style)
	var (
		display, float                     string
		displayDecl, floatDecl, marginDecl *imageCSSDecl
		marginLeftDecl, marginRightDecl    *imageCSSDecl
	)
	for index := range decls {
		decl := &decls[index]
		value := strings.ToLower(strings.TrimSpace(decl.value))
		switch decl.name {
		case "display":
			display, displayDecl = value, decl
		case "float":
			float, floatDecl = value, decl
		case "margin":
			marginDecl = decl
		case "margin-left":
			marginLeftDecl = decl
		case "margin-right":
			marginRightDecl = decl
		}
	}
	block := isBlockImageDisplay(display)
	if !block && float == "" {
		return style, false
	}
	var edits []ImageEdit
	var additions []string
	setValue := func(decl *imageCSSDecl, value string) {
		if decl != nil && decl.value != value {
			edits = append(edits, ImageEdit{Start: decl.valueStart, End: decl.valueEnd, Text: value})
		}
	}
	if floatDecl != nil {
		switch align {
		case ImageAlignStart:
			setValue(floatDecl, "left")
		case ImageAlignEnd:
			setValue(floatDecl, "right")
		default:
			setValue(floatDecl, "none")
			if !block {
				if displayDecl != nil {
					setValue(displayDecl, "block")
				} else {
					additions = append(additions, "display: block")
				}
			}
		}
	}
	if floatDecl != nil && align != ImageAlignCenter {
		updated := applyImageEdits(style, edits)
		for _, decl := range additions {
			updated = appendImageStyleDecl(updated, decl)
		}
		return updated, updated != style
	}
	left, right := "0", "0"
	switch align {
	case ImageAlignCenter:
		left, right = "auto", "auto"
	case ImageAlignEnd:
		left, right = "auto", "0"
	}
	switch {
	case marginLeftDecl != nil || marginRightDecl != nil:
		if marginLeftDecl != nil {
			setValue(marginLeftDecl, left)
		} else {
			additions = append(additions, "margin-left: "+left)
		}
		if marginRightDecl != nil {
			setValue(marginRightDecl, right)
		} else {
			additions = append(additions, "margin-right: "+right)
		}
	case marginDecl != nil:
		tokens := splitCSSValueTokens(marginDecl.value)
		if len(tokens) >= 1 && len(tokens) <= 4 {
			top, bottom := tokens[0], tokens[0]
			if len(tokens) >= 3 {
				bottom = tokens[2]
			}
			value := ""
			switch {
			case top == bottom && left == right:
				if top == left {
					value = top
				} else {
					value = top + " " + left
				}
			case left == right:
				value = top + " " + left + " " + bottom
			default:
				value = top + " " + right + " " + bottom + " " + left
			}
			setValue(marginDecl, value)
		} else {
			additions = append(additions, "margin-left: "+left, "margin-right: "+right)
		}
	default:
		switch align {
		case ImageAlignCenter:
			additions = append(additions, "margin: 0 auto")
		case ImageAlignEnd:
			additions = append(additions, "margin: 0 0 0 auto")
		default:
			additions = append(additions, "margin: 0")
		}
	}
	updated := applyImageEdits(style, edits)
	for _, decl := range additions {
		updated = appendImageStyleDecl(updated, decl)
	}
	return updated, updated != style
}

func appendImageStyleDecl(style, decl string) string {
	trimmed := strings.TrimRight(style, " \t\r\n")
	if trimmed == "" {
		return decl + ";"
	}
	if !strings.HasSuffix(trimmed, ";") {
		trimmed += ";"
	}
	return trimmed + " " + decl + ";"
}

func htmlImageBlockBounds(src string, blk ImageBlock) (int, int, bool) {
	if len(blk.Items) == 0 {
		return 0, 0, false
	}
	if blk.HTMLEnd > blk.HTMLStart && blk.HTMLEnd <= len(src) {
		first, last := blk.Items[0], blk.Items[len(blk.Items)-1]
		if first.Start < blk.HTMLStart || last.End > blk.HTMLEnd {
			return 0, 0, false
		}
		return blk.HTMLStart, blk.HTMLEnd, true
	}
	items := blk.Items
	first, last := items[0], items[len(items)-1]
	if first.Start < 0 || first.End > len(src) || first.Start >= first.End ||
		last.Start < 0 || last.End > len(src) || last.Start >= last.End {
		return 0, 0, false
	}
	start := first.Start
	for start > 0 && src[start-1] != '\n' && src[start-1] != '\r' {
		start--
	}
	end := last.End
	for end < len(src) && src[end] != '\n' && src[end] != '\r' {
		end++
	}
	if at := strings.IndexByte(src[start:first.Start+1], '<'); at >= 0 {
		start += at
	}
	if at := strings.LastIndexByte(src[last.End:end], '>'); at >= 0 {
		end = last.End + at + 1
	}
	return start, end, start < end
}

func scanHTMLImageWrappers(raw string) (first *htmlImageWrapper, aligned *htmlImageWrapper) {
	z := html.NewTokenizer(strings.NewReader(raw))
	offset := 0
	centerDepth := 0
	var center *htmlImageWrapper
	for {
		tt := z.Next()
		start := offset
		offset += len(z.Raw())
		switch tt {
		case html.ErrorToken:
			return first, aligned
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if tag != "center" && tag != "p" && tag != "div" && tag != "figure" {
				continue
			}
			attrs := readHTMLAttrs(z, hasAttr)
			w := &htmlImageWrapper{htmlWrapTag: htmlWrapTag{tag: tag, start: start, end: offset}}
			if tag == "center" {
				w.align, w.hasAlign = ImageAlignCenter, true
				if tt == html.StartTagToken {
					centerDepth++
					if center == nil {
						center = w
					}
				}
			} else if a, ok := parseHTMLAlign(attrs["align"], attrs["style"]); ok {
				w.align, w.hasAlign = a, true
			}
			if first == nil {
				first = w
			}
			if w.hasAlign && aligned == nil {
				aligned = w
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			if strings.ToLower(string(tn)) == "center" && centerDepth > 0 {
				centerDepth--
				if centerDepth == 0 && center != nil {
					center.closingStart, center.closingEnd = start, offset
				}
			}
		}
	}
}

func renameHTMLStartTag(tag, name string) (string, bool) {
	nameStart, nameEnd, _, _, _, ok := scanHTMLStartTag(tag)
	if !ok {
		return "", false
	}
	return tag[:nameStart] + name + tag[nameEnd:], true
}

func setHTMLStartTagAlign(tag string, align ImageAlign, add bool) (string, bool) {
	_, _, attrs, closeAt, _, ok := scanHTMLStartTag(tag)
	if !ok {
		return "", false
	}
	value := imageAlignValue(align)
	alignFound, styleFound := false, false
	var edits []ImageEdit
	for _, attr := range attrs {
		switch strings.ToLower(attr.name) {
		case "align":
			alignFound = true
			if !attr.hasValue {
				edits = append(edits, ImageEdit{Start: attr.nameEnd, End: attr.nameEnd, Text: `="` + value + `"`})
				continue
			}
			if !strings.EqualFold(tag[attr.valueStart:attr.valueEnd], value) {
				edits = append(edits, ImageEdit{Start: attr.valueStart, End: attr.valueEnd, Text: value})
			}
		case "style":
			if !attr.hasValue {
				continue
			}
			style := tag[attr.valueStart:attr.valueEnd]
			updated, found, changed := replaceCSSProperty(style, "text-align", value)
			if !found {
				continue
			}
			styleFound = true
			if !changed {
				continue
			}
			text := updated
			if attr.quote == 0 {
				text = `"` + strings.ReplaceAll(updated, `"`, "&quot;") + `"`
			}
			edits = append(edits, ImageEdit{Start: attr.valueStart, End: attr.valueEnd, Text: text})
		}
	}
	if len(edits) == 0 {
		if !add || alignFound || styleFound {
			return tag, false
		}
		space := " "
		if closeAt > 0 && (tag[closeAt-1] == ' ' || tag[closeAt-1] == '\t') {
			space = ""
		}
		edits = append(edits, ImageEdit{Start: closeAt, End: closeAt, Text: space + `align="` + value + `"`})
	}
	updated := applyImageEdits(tag, edits)
	return updated, updated != tag
}

// replaceCSSProperty 替换内联 CSS 字符串中指定属性（不区分大小写）的值，返回更新后文本、是否命中及是否变化
func replaceCSSProperty(style, prop, value string) (string, bool, bool) {
	var b strings.Builder
	found := false
	pos := 0
	for pos < len(style) {
		segStart := pos
		semi := strings.IndexByte(style[pos:], ';')
		var segEnd int
		if semi < 0 {
			segEnd = len(style)
			pos = len(style)
		} else {
			segEnd = pos + semi
			pos = segEnd + 1
		}
		seg := style[segStart:segEnd]
		colon := strings.IndexByte(seg, ':')
		if colon >= 0 && strings.EqualFold(strings.TrimSpace(seg[:colon]), prop) {
			valStart := colon + 1
			for valStart < len(seg) && (seg[valStart] == ' ' || seg[valStart] == '\t' || seg[valStart] == '\r' || seg[valStart] == '\n') {
				valStart++
			}
			if !found {
				b.Grow(len(style) + len(value))
				b.WriteString(style[:segStart])
				found = true
			}
			b.WriteString(seg[:valStart])
			b.WriteString(value)
			if segEnd < len(style) {
				b.WriteByte(';')
			}
			continue
		}
		if found {
			b.WriteString(seg)
			if segEnd < len(style) {
				b.WriteByte(';')
			}
		}
	}
	if !found {
		return style, false, false
	}
	updated := b.String()
	return updated, true, updated != style
}

func imageAlignValue(align ImageAlign) string {
	switch align {
	case ImageAlignCenter:
		return "center"
	case ImageAlignEnd:
		return "right"
	default:
		return "left"
	}
}

func applyImageEdits(s string, edits []ImageEdit) string {
	sort.Slice(edits, func(i, j int) bool { return edits[i].Start > edits[j].Start })
	for _, edit := range edits {
		if edit.Start < 0 || edit.End < edit.Start || edit.End > len(s) {
			continue
		}
		s = s[:edit.Start] + edit.Text + s[edit.End:]
	}
	return s
}

// mergeImageEdits 将同一图片的多个局部修改合并成一个连续区间
func mergeImageEdits(src string, edits []ImageEdit) (ImageEdit, bool) {
	if len(edits) == 0 {
		return ImageEdit{}, false
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	start, end := edits[0].Start, edits[0].End
	for index, edit := range edits {
		if edit.Start < 0 || edit.End < edit.Start || edit.End > len(src) ||
			index > 0 && edit.Start < end {
			return ImageEdit{}, false
		}
		if index == 0 {
			start = edit.Start
		}
		end = edit.End
	}
	var b strings.Builder
	b.Grow(end - start + len(edits)*16)
	prev := start
	for _, edit := range edits {
		b.WriteString(src[prev:edit.Start])
		b.WriteString(edit.Text)
		prev = edit.End
	}
	b.WriteString(src[prev:end])
	return ImageEdit{Start: start, End: end, Text: b.String()}, true
}

func scanHTMLStartTag(tag string) (nameStart, nameEnd int, attrs []htmlStartAttr, closeAt int, selfClose bool, ok bool) {
	if len(tag) == 0 || tag[0] != '<' {
		return 0, 0, nil, 0, false, false
	}
	i := 1
	for i < len(tag) && isHTMLSpace(tag[i]) {
		i++
	}
	nameStart = i
	for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	nameEnd = i
	for i < len(tag) {
		for i < len(tag) && isHTMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) {
			return 0, 0, nil, 0, false, false
		}
		if tag[i] == '>' {
			return nameStart, nameEnd, attrs, i, false, true
		}
		if tag[i] == '/' && i+1 < len(tag) && tag[i+1] == '>' {
			return nameStart, nameEnd, attrs, i, true, true
		}
		attr := htmlStartAttr{nameStart: i}
		for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		attr.nameEnd = i
		attr.name = tag[attr.nameStart:attr.nameEnd]
		for i < len(tag) && isHTMLSpace(tag[i]) {
			i++
		}
		if i < len(tag) && tag[i] == '=' {
			i++
			for i < len(tag) && isHTMLSpace(tag[i]) {
				i++
			}
			attr.hasValue = true
			if i < len(tag) && (tag[i] == '"' || tag[i] == '\'') {
				attr.quote = tag[i]
				i++
				attr.valueStart = i
				for i < len(tag) && tag[i] != attr.quote {
					i++
				}
				attr.valueEnd = i
				if i < len(tag) {
					i++
				}
			} else {
				attr.valueStart = i
				for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '>' {
					i++
				}
				attr.valueEnd = i
			}
		}
		attrs = append(attrs, attr)
	}
	return 0, 0, nil, 0, false, false
}
