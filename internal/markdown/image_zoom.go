package markdown

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var imageStyleZoom = regexp.MustCompile(`(?i)(^|;)(\s*zoom\s*:\s*)[^;]*`)

// RewriteImageZoom replaces the target image's source markup with the requested CSS zoom.
func RewriteImageZoom(src string, blk ImageBlock, target int, percent float32) (start, end int, replacement string, ok bool) {
	items := blk.Items
	if target < 0 || target >= len(items) || percent <= 0 {
		return 0, 0, "", false
	}
	item := items[target]
	if item.Start < 0 || item.End > len(src) || item.Start >= item.End {
		return 0, 0, "", false
	}
	zoom := strconv.FormatFloat(float64(percent), 'f', -1, 32) + "%"
	markup := src[item.Start:item.End]
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(markup)), "<img") {
		updated, ok := setHTMLImageZoom(markup, zoom)
		if !ok {
			return 0, 0, "", false
		}
		return item.Start, item.End, updated, true
	}
	if len(items) > 1 {
		return rewriteImageBlockMarkdown(src, blk, target, zoom)
	}
	start, end = item.Start, item.End
	if item.Link != "" {
		if item.LinkStart >= item.LinkEnd || item.LinkEnd > len(src) {
			return 0, 0, "", false
		}
		start, end = item.LinkStart, item.LinkEnd
		replacement = markdownLinkedImageHTML(item, zoom)
	} else {
		replacement = markdownImageHTML(item, zoom)
	}
	if blk.AlignAttrEnd > blk.AlignAttrStart && blk.AlignAttrStart >= end && blk.AlignAttrEnd <= len(src) {
		end = blk.AlignAttrEnd
	}
	return start, end, wrapMarkdownImageAlign(replacement, blk.Align), true
}

func rewriteImageBlockMarkdown(src string, blk ImageBlock, target int, zoom string) (start, end int, replacement string, ok bool) {
	items := blk.Items
	type imageRange struct{ start, end int }
	ranges := make([]imageRange, len(items))
	for index, item := range items {
		start, end := item.Start, item.End
		if item.Link != "" {
			if item.LinkStart >= item.LinkEnd || item.LinkEnd > len(src) {
				return 0, 0, "", false
			}
			start, end = item.LinkStart, item.LinkEnd
		}
		if start < 0 || end > len(src) || start >= end || index > 0 && start < ranges[index-1].end {
			return 0, 0, "", false
		}
		ranges[index] = imageRange{start: start, end: end}
	}
	var b strings.Builder
	first, contentEnd := ranges[0].start, ranges[len(ranges)-1].end
	end = contentEnd
	if blk.AlignAttrEnd > blk.AlignAttrStart && blk.AlignAttrStart >= contentEnd && blk.AlignAttrEnd <= len(src) {
		end = blk.AlignAttrEnd
	}
	prev := first
	for index, item := range items {
		b.WriteString(src[prev:ranges[index].start])
		tag := src[item.Start:item.End]
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag)), "<img") {
			if index == target {
				updated, ok := setHTMLImageZoom(tag, zoom)
				if !ok {
					return 0, 0, "", false
				}
				b.WriteString(updated)
			} else {
				b.WriteString(tag)
			}
		} else {
			imageZoom := ""
			if index == target {
				imageZoom = zoom
			} else if item.Zoom > 0 {
				imageZoom = strconv.FormatFloat(float64(item.Zoom*100), 'f', -1, 32) + "%"
			}
			if item.Link != "" {
				b.WriteString(markdownLinkedImageHTML(item, imageZoom))
			} else {
				b.WriteString(markdownImageHTML(item, imageZoom))
			}
		}
		prev = ranges[index].end
	}
	b.WriteString(src[prev:contentEnd])
	return first, end, wrapMarkdownImageAlign(b.String(), blk.Align), true
}

func markdownImageHTML(item ImageItem, zoom string) string {
	var b strings.Builder
	b.WriteString(`<img src="`)
	b.WriteString(html.EscapeString(item.Src))
	b.WriteString(`" alt="`)
	b.WriteString(html.EscapeString(item.Alt))
	b.WriteString(`"`)
	if item.Title != "" {
		b.WriteString(` title="`)
		b.WriteString(html.EscapeString(item.Title))
		b.WriteString(`"`)
	}
	if zoom != "" {
		b.WriteString(` style="zoom: `)
		b.WriteString(zoom)
		b.WriteString(`;"`)
	}
	b.WriteString(`>`)
	return b.String()
}

func markdownLinkedImageHTML(item ImageItem, zoom string) string {
	linked := item
	if item.LinkTitle != "" && item.Title == item.LinkTitle {
		linked.Title = ""
	}
	var b strings.Builder
	b.WriteString(`<a href="`)
	b.WriteString(html.EscapeString(item.Link))
	b.WriteString(`"`)
	if item.LinkTitle != "" {
		b.WriteString(` title="`)
		b.WriteString(html.EscapeString(item.LinkTitle))
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	b.WriteString(markdownImageHTML(linked, zoom))
	b.WriteString(`</a>`)
	return b.String()
}

func wrapMarkdownImageAlign(html string, align ImageAlign) string {
	if align == ImageAlignStart {
		return html
	}
	return `<p align="` + imageAlignValue(align) + `">` + html + `</p>`
}

func setHTMLImageZoom(tag, zoom string) (string, bool) {
	i := 0
	for i < len(tag) && isHTMLSpace(tag[i]) {
		i++
	}
	if i >= len(tag) || tag[i] != '<' {
		return "", false
	}
	i++
	for i < len(tag) && isHTMLSpace(tag[i]) {
		i++
	}
	nameStart := i
	for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	if !strings.EqualFold(tag[nameStart:i], "img") {
		return "", false
	}
	for i < len(tag) {
		for i < len(tag) && isHTMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] == '>' || tag[i] == '/' && i+1 < len(tag) && tag[i+1] == '>' {
			break
		}
		attrStart := i
		for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		if attrStart == i {
			i++
			continue
		}
		name := tag[attrStart:i]
		for i < len(tag) && isHTMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			continue
		}
		i++
		for i < len(tag) && isHTMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) {
			break
		}
		valueStart, valueEnd, quote := i, i, byte(0)
		if tag[i] == '"' || tag[i] == '\'' {
			quote = tag[i]
			i++
			valueStart = i
			for i < len(tag) && tag[i] != quote {
				i++
			}
			valueEnd = i
			if i < len(tag) {
				i++
			}
		} else {
			for i < len(tag) && !isHTMLSpace(tag[i]) && tag[i] != '>' {
				i++
			}
			valueEnd = i
		}
		if strings.EqualFold(name, "style") {
			updated := updateImageStyleZoom(tag[valueStart:valueEnd], zoom)
			if quote != 0 {
				return tag[:valueStart] + updated + tag[valueEnd:], true
			}
			return tag[:valueStart] + `"` + strings.ReplaceAll(updated, `"`, "&quot;") + `"` + tag[valueEnd:], true
		}
	}
	closeAt := strings.LastIndexByte(tag, '>')
	if closeAt < 0 {
		return "", false
	}
	insertAt := closeAt
	if insertAt > 0 && tag[insertAt-1] == '/' {
		insertAt--
	}
	for insertAt > 0 && isHTMLSpace(tag[insertAt-1]) {
		insertAt--
	}
	return tag[:insertAt] + ` style="zoom: ` + zoom + `;"` + tag[insertAt:], true
}

func updateImageStyleZoom(style, zoom string) string {
	if imageStyleZoom.MatchString(style) {
		return imageStyleZoom.ReplaceAllString(style, "${1}${2}"+zoom)
	}
	trimmed := strings.TrimRight(style, " \t")
	if trimmed == "" {
		return "zoom: " + zoom + ";"
	}
	if strings.HasSuffix(trimmed, ";") {
		return trimmed + " zoom: " + zoom + ";"
	}
	return trimmed + "; zoom: " + zoom + ";"
}

func isHTMLSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\f':
		return true
	}
	return false
}
