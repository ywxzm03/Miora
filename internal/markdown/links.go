package markdown

import (
	"strings"
	"unicode/utf8"
)

// EditorURLSpan locates a hyperlink or remote image URL within a single Markdown line.
type EditorURLSpan struct {
	Start int    // byte start offset within the line
	End   int    // byte end offset within the line (exclusive)
	URL   string // extracted URL string
}

// FindMarkdownLineURLs returns non-overlapping hyperlink and remote image URL
// byte spans on a single non-fenced Markdown line, skipping inline code spans
// and HTML comments.
func FindMarkdownLineURLs(line string) []EditorURLSpan {
	return AppendMarkdownLineURLs(line, nil)
}

// AppendMarkdownLineURLs 将单行中的超链接与远程图片 URL 范围追加到 dst，供热路径复用切片缓冲
func AppendMarkdownLineURLs(line string, dst []EditorURLSpan) []EditorURLSpan {
	if !strings.Contains(line, "://") && !strings.Contains(line, "mailto:") {
		return dst
	}

	// Check reference link definition at line start: [id]: https://...
	if span, ok := scanRefDefURL(line); ok {
		return append(dst, span)
	}

	scanMarkdownInlineURLs(line, 0, len(line), &dst)
	return dst
}

func scanRefDefURL(line string) (EditorURLSpan, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || line[i] != '[' {
		return EditorURLSpan{}, false
	}
	closeIdx := strings.Index(line[i+1:], "]:")
	if closeIdx <= 0 {
		return EditorURLSpan{}, false
	}
	j := i + 1 + closeIdx + 2
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	if j >= len(line) {
		return EditorURLSpan{}, false
	}
	if line[j] == '<' {
		end := strings.IndexByte(line[j+1:], '>')
		if end <= 0 {
			return EditorURLSpan{}, false
		}
		start, stop := j+1, j+1+end
		if isHyperlinkURL(line[start:stop]) {
			return EditorURLSpan{Start: start, End: stop, URL: line[start:stop]}, true
		}
		return EditorURLSpan{}, false
	}
	start := j
	for j < len(line) && line[j] != ' ' && line[j] != '\t' {
		j++
	}
	if isHyperlinkURL(line[start:j]) {
		return EditorURLSpan{Start: start, End: j, URL: line[start:j]}, true
	}
	return EditorURLSpan{}, false
}

func scanMarkdownInlineURLs(line string, from, to int, out *[]EditorURLSpan) {
	for i := from; i < to; {
		c := line[i]
		switch {
		case c == '\\' && i+1 < to:
			i += 2

		case c == '`':
			if end := scanCodeSpanEnd(line[:to], i); end > i {
				i = end
			} else {
				i += countRun(line[:to], i, '`')
			}

		case strings.HasPrefix(line[i:to], "<!--"):
			if end := strings.Index(line[i+4:to], "-->"); end >= 0 {
				i = i + 4 + end + 3
			} else {
				return
			}

		case c == '!' && i+1 < to && line[i+1] == '[':
			if next, ok := scanBracketDestURL(line, i+1, to, true, out); ok {
				i = next
				continue
			}
			i += 2

		case c == '[':
			if next, ok := scanBracketDestURL(line, i, to, false, out); ok {
				i = next
				continue
			}
			i++

		case c == '<':
			if end := strings.IndexByte(line[i+1:to], '>'); end > 0 {
				innerStart, innerEnd := i+1, i+1+end
				inner := line[innerStart:innerEnd]
				if isHyperlinkURL(inner) && !strings.ContainsAny(inner, " \t") {
					*out = append(*out, EditorURLSpan{Start: innerStart, End: innerEnd, URL: inner})
				} else {
					scanHTMLAttrURLs(line, i, innerEnd+1, out)
				}
				i = innerEnd + 1
				continue
			}
			i++

		case hasURLSchemePrefix(line[i:to]):
			end := scanBareURLEnd(line, i, to)
			if end > i {
				*out = append(*out, EditorURLSpan{Start: i, End: end, URL: line[i:end]})
				i = end
				continue
			}
			i++

		default:
			i++
		}
	}
}

// scanBracketDestURL parses [label](dest) or ![alt](dest) starting at '['.
// Any nested image/link URLs inside [...] are scanned in document order before
// emitting the outer destination URL.
func scanBracketDestURL(line string, openBracket, limit int, isImage bool, out *[]EditorURLSpan) (int, bool) {
	closeBracket := findMatchingBracket(line, openBracket, limit)
	if closeBracket < 0 || closeBracket+1 >= limit || line[closeBracket+1] != '(' {
		return 0, false
	}
	destStart, destEnd, closeParen, ok := parseParenDest(line, closeBracket+1, limit)
	if !ok {
		return 0, false
	}
	scanMarkdownInlineURLs(line, openBracket+1, closeBracket, out)

	dest := line[destStart:destEnd]
	match := isHyperlinkURL(dest)
	if isImage {
		match = isRemoteHTTPURL(dest)
	}
	if match {
		*out = append(*out, EditorURLSpan{Start: destStart, End: destEnd, URL: dest})
	}
	return closeParen + 1, true
}

func findMatchingBracket(line string, open, limit int) int {
	depth := 0
	for i := open; i < limit; {
		switch line[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(line[:limit], i); end > i {
				i = end
			} else {
				i += countRun(line[:limit], i, '`')
			}
		case '[':
			depth++
			i++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

func parseParenDest(line string, openParen, limit int) (destStart, destEnd, closeParen int, ok bool) {
	i := openParen + 1
	for i < limit && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= limit || line[i] == ')' {
		return 0, 0, 0, false
	}
	if line[i] == '<' {
		gt := strings.IndexByte(line[i+1:limit], '>')
		if gt <= 0 {
			return 0, 0, 0, false
		}
		destStart = i + 1
		destEnd = i + 1 + gt
		j := destEnd + 1
		cp := findClosingParen(line, j, limit)
		if cp < 0 {
			return 0, 0, 0, false
		}
		return destStart, destEnd, cp, true
	}

	destStart = i
	parens := 0
	for i < limit {
		c := line[i]
		if c == '\\' && i+1 < limit {
			i += 2
			continue
		}
		if c == ' ' || c == '\t' {
			break
		}
		if c == '(' {
			parens++
		} else if c == ')' {
			if parens == 0 {
				return destStart, i, i, i > destStart
			}
			parens--
		}
		i++
	}
	destEnd = i
	cp := findClosingParen(line, i, limit)
	if cp < 0 || destEnd <= destStart {
		return 0, 0, 0, false
	}
	return destStart, destEnd, cp, true
}

func findClosingParen(line string, from, limit int) int {
	var quote byte
	for i := from; i < limit; i++ {
		c := line[i]
		if c == '\\' && i+1 < limit {
			i++
			continue
		}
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
		if c == ')' {
			return i
		}
	}
	return -1
}

func scanHTMLAttrURLs(line string, from, to int, out *[]EditorURLSpan) {
	tag := line[from:to]
	lower := strings.ToLower(tag)
	isImg := strings.HasPrefix(lower, "<img") && len(lower) > 4 && (lower[4] == ' ' || lower[4] == '\t' || lower[4] == '/')
	isAnchor := strings.HasPrefix(lower, "<a") && len(lower) > 2 && (lower[2] == ' ' || lower[2] == '\t')
	if !isImg && !isAnchor {
		return
	}
	attr := "href"
	if isImg {
		attr = "src"
	}
	pos := 0
	for {
		idx := strings.Index(lower[pos:], attr)
		if idx < 0 {
			return
		}
		idx += pos
		if idx > 0 && isASCIIAlpha(lower[idx-1]) {
			pos = idx + len(attr)
			continue
		}
		j := idx + len(attr)
		for j < len(tag) && (tag[j] == ' ' || tag[j] == '\t') {
			j++
		}
		if j >= len(tag) || tag[j] != '=' {
			pos = j
			continue
		}
		j++
		for j < len(tag) && (tag[j] == ' ' || tag[j] == '\t') {
			j++
		}
		if j >= len(tag) || (tag[j] != '"' && tag[j] != '\'') {
			pos = j
			continue
		}
		q := tag[j]
		valStart := j + 1
		endRel := strings.IndexByte(tag[valStart:], q)
		if endRel <= 0 {
			return
		}
		valEnd := valStart + endRel
		val := tag[valStart:valEnd]
		match := isHyperlinkURL(val)
		if isImg {
			match = isRemoteHTTPURL(val)
		}
		if match {
			*out = append(*out, EditorURLSpan{Start: from + valStart, End: from + valEnd, URL: val})
		}
		pos = valEnd + 1
	}
}

func hasURLSchemePrefix(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

func isRemoteHTTPURL(s string) bool {
	if strings.HasPrefix(s, "https://") {
		return len(s) > len("https://")
	}
	if strings.HasPrefix(s, "http://") {
		return len(s) > len("http://")
	}
	return false
}

func isHyperlinkURL(s string) bool {
	if isRemoteHTTPURL(s) {
		return true
	}
	return strings.HasPrefix(s, "mailto:") && len(s) > len("mailto:")
}

func scanBareURLEnd(line string, start, limit int) int {
	j := start
	for j < limit {
		c := line[j]
		if c <= ' ' || c == '<' || c == '>' || c == '"' || c == '\'' || c == '`' {
			break
		}
		if c >= utf8.RuneSelf {
			r, _ := utf8.DecodeRuneInString(line[j:limit])
			if isPreviewSpace(r) || isPreviewCJK(r) {
				break
			}
		}
		j++
	}
	for j > start {
		last := line[j-1]
		if strings.IndexByte(".,;:!?]", last) >= 0 {
			j--
			continue
		}
		if last == ')' && strings.Count(line[start:j], ")") > strings.Count(line[start:j], "(") {
			j--
			continue
		}
		break
	}
	if !isRemoteHTTPURL(line[start:j]) {
		return start
	}
	return j
}
