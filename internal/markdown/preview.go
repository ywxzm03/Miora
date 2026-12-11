package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/markdown/parser"
)

type byteReplacement struct {
	start int
	end   int
	text  string
}

// NormalizePreviewMarkdown prepares Markdown source for preview rendering while
// strictly preserving line counts so source-line mappings (e.g. code block fence
// editing) remain exact:
//  1. Strips HTML comments outside code/math/frontmatter so they stay hidden without
//     leaving blank layout gaps.
//  2. Marks blank lines inside matched <details>...</details> and <table>...</table>
//     blocks so CommonMark keeps each as one HTMLBlock for collapsible/table rendering.
//  3. Rewrites non-flanking **...** pairs wrapping inline code spans into
//     <strong>...</strong> so CommonMark delimiter rules do not leave literal asterisks.
func NormalizePreviewMarkdown(src string) string {
	out := src
	if strings.Contains(out, "<!--") {
		out = stripPreviewHTMLComments(out)
	}
	if hasCaseInsensitiveSubstr(out, "<details") || hasCaseInsensitiveSubstr(out, "<table") {
		out = preserveHTMLContainerBlankLines(out)
	}
	if strings.Contains(out, "**") && strings.Contains(out, "`") {
		out = rewriteNonFlankingBoldCode(out)
	}
	return out
}

func rewriteNonFlankingBoldCode(src string) string {
	d := parser.New(PreviewExtensions)
	d.Set(src)

	var reps []byteReplacement
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
			if b.Start >= b.End {
				continue
			}
			reps = appendBoldCodeRewrites(reps, src, b.Start, b.End)
		}
	}
	return applyReplacements(src, reps)
}

func stripPreviewHTMLComments(src string) string {
	d := parser.New(PreviewExtensions)
	d.Set(src)

	var reps []byteReplacement
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Start >= b.End {
			continue
		}
		switch b.Kind {
		case parser.HTMLBlock:
			reps = appendHTMLBlockCommentStrips(reps, src, b.Start, b.End)
		case parser.Paragraph, parser.Heading, parser.TableCell:
			reps = appendInlineCommentStrips(reps, src, b.Start, b.End)
		}
	}
	return applyReplacements(src, reps)
}

func appendHTMLBlockCommentStrips(reps []byteReplacement, src string, base, limit int) []byteReplacement {
	seg := src[base:limit]
	var fenceChar byte
	fenceLen := 0

	for i := 0; i < len(seg); {
		if i == 0 || seg[i-1] == '\n' {
			lineEnd := strings.IndexByte(seg[i:], '\n')
			var line string
			if lineEnd < 0 {
				line = seg[i:]
			} else {
				line = seg[i : i+lineEnd]
			}
			trimmed := strings.TrimLeft(strings.TrimRight(line, "\r"), " \t")
			if fenceLen > 0 {
				if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
					fenceChar, fenceLen = 0, 0
				}
				if lineEnd < 0 {
					break
				}
				i += lineEnd + 1
				continue
			}
			if ch, n, ok := openingFencePrefix(trimmed); ok {
				fenceChar, fenceLen = ch, n
				if lineEnd < 0 {
					break
				}
				i += lineEnd + 1
				continue
			}
		}

		if strings.HasPrefix(seg[i:], "<!--") {
			endRel := strings.Index(seg[i+4:], "-->")
			if endRel < 0 {
				end := len(seg)
				reps = append(reps, byteReplacement{
					start: base + i,
					end:   base + end,
					text:  strings.Repeat("\n", strings.Count(seg[i:end], "\n")),
				})
				break
			}
			end := i + 4 + endRel + 3
			reps = append(reps, byteReplacement{
				start: base + i,
				end:   base + end,
				text:  strings.Repeat("\n", strings.Count(seg[i:end], "\n")),
			})
			i = end
			continue
		}
		i++
	}
	return reps
}

func appendInlineCommentStrips(reps []byteReplacement, src string, base, limit int) []byteReplacement {
	seg := src[base:limit]
	for i := 0; i < len(seg); {
		switch seg[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(seg, i); end > i {
				i = end
			} else {
				i += countRun(seg, i, '`')
			}
		case '<':
			if strings.HasPrefix(seg[i:], "<!--") {
				if endRel := strings.Index(seg[i+4:], "-->"); endRel >= 0 {
					end := i + 4 + endRel + 3
					// Single-line inline comments can be removed cleanly without altering
					// line counts or splitting paragraphs; multi-line inline comments are
					// hidden directly by the rich inline HTML renderer.
					if !strings.ContainsRune(seg[i:end], '\n') {
						reps = append(reps, byteReplacement{start: base + i, end: base + end, text: ""})
					}
					i = end
					continue
				}
			}
			i++
		default:
			i++
		}
	}
	return reps
}

func preserveHTMLContainerBlankLines(src string) string {
	lines := strings.Split(src, "\n")
	startLine := 0

	// Skip YAML (---) or TOML (+++) front matter at document start.
	if len(lines) > 1 {
		first := strings.TrimRight(lines[0], " \t\r")
		if first == "---" || first == "+++" {
			for j := 1; j < len(lines); j++ {
				if strings.TrimRight(lines[j], " \t\r") == first {
					startLine = j + 1
					break
				}
			}
		}
	}

	modified := false
	var fenceChar byte
	fenceLen := 0

	for i := startLine; i < len(lines); i++ {
		trimmed := strings.TrimLeft(strings.TrimRight(lines[i], "\r"), " \t")
		if fenceLen > 0 {
			if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if ch, n, ok := openingFencePrefix(trimmed); ok {
			fenceChar, fenceLen = ch, n
			continue
		}

		tag := ""
		switch {
		case hasTagPrefix(trimmed, "details"):
			tag = "details"
		case hasTagPrefix(trimmed, "table"):
			tag = "table"
		default:
			continue
		}

		endLine := findClosingTagLine(lines, i, tag)
		if endLine <= i {
			continue
		}
		for k := i + 1; k < endLine; k++ {
			if strings.TrimSpace(lines[k]) == "" {
				cr := ""
				if strings.HasSuffix(lines[k], "\r") {
					cr = "\r"
				}
				lines[k] = mdxBlankLineSentinel + cr
				modified = true
			}
		}
		i = endLine
	}

	if !modified {
		return src
	}
	return strings.Join(lines, "\n")
}

// findClosingTagLine returns the line index holding the matching </tag> for an
// opening <tag> on openLine, or -1 if unclosed. Respects nested <tag> and fenced code.
func findClosingTagLine(lines []string, openLine int, tag string) int {
	depth := 0
	var fenceChar byte
	fenceLen := 0

	for i := openLine; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if i > openLine {
			if fenceLen > 0 {
				if isClosingFenceLine(trimmed, fenceChar, fenceLen) {
					fenceChar, fenceLen = 0, 0
				}
				continue
			}
			if ch, n, ok := openingFencePrefix(trimmed); ok {
				fenceChar, fenceLen = ch, n
				continue
			}
		}

		for j := 0; j < len(line); {
			if line[j] != '<' {
				j++
				continue
			}
			if hasTagPrefix(line[j:], tag) {
				if end := findTagClose(line, j); end > j {
					depth++
					j = end
					continue
				}
			}
			if len(line[j:]) >= len(tag)+3 && line[j+1] == '/' && strings.EqualFold(line[j+2:j+2+len(tag)], tag) {
				if end := findTagClose(line, j); end > j && strings.TrimSpace(line[j+2+len(tag):end-1]) == "" {
					depth--
					if depth == 0 {
						return i
					}
					j = end
					continue
				}
			}
			j++
		}
	}
	return -1
}

func hasCaseInsensitiveSubstr(s, lowerNeedle string) bool {
	if len(s) < len(lowerNeedle) {
		return false
	}
	firstLower := lowerNeedle[0]
	firstUpper := firstLower
	if firstLower >= 'a' && firstLower <= 'z' {
		firstUpper = firstLower - 'a' + 'A'
	}
	for i := 0; i <= len(s)-len(lowerNeedle); i++ {
		if (s[i] == firstLower || s[i] == firstUpper) && strings.EqualFold(s[i:i+len(lowerNeedle)], lowerNeedle) {
			return true
		}
	}
	return false
}

func applyReplacements(src string, reps []byteReplacement) string {
	if len(reps) == 0 {
		return src
	}
	var out strings.Builder
	out.Grow(len(src) + len(reps)*8)
	cursor := 0
	for _, r := range reps {
		out.WriteString(src[cursor:r.start])
		out.WriteString(r.text)
		cursor = r.end
	}
	out.WriteString(src[cursor:])
	return out.String()
}

func appendBoldCodeRewrites(reps []byteReplacement, src string, base, limit int) []byteReplacement {
	seg := src[base:limit]
	for i := 0; i < len(seg); {
		switch seg[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(seg, i); end > i {
				i = end
			} else {
				i += countRun(seg, i, '`')
			}
		case '<':
			if end := scanAngleEnd(seg, i); end > i {
				i = end
			} else {
				i++
			}
		case '*':
			run := countRun(seg, i, '*')
			if run != 2 {
				i += run
				continue
			}
			afterOpen, afterOpenSize := utf8.DecodeRuneInString(seg[i+2:])
			if afterOpenSize == 0 || isPreviewSpace(afterOpen) {
				i += 2
				continue
			}
			beforeOpen := prevRuneOrNewline(seg, i)
			closePos, hasCode := findMatchingBoldClose(seg, i+2)
			if closePos < 0 {
				i += 2
				continue
			}
			beforeClose := prevRuneOrNewline(seg, closePos)
			afterClose := nextRuneOrNewline(seg, closePos+2)
			if !canStarOpen(beforeOpen, afterOpen) || !canStarClose(beforeClose, afterClose) {
				if hasCode {
					reps = append(reps,
						byteReplacement{start: base + i, end: base + i + 2, text: "<strong>"},
						byteReplacement{start: base + closePos, end: base + closePos + 2, text: "</strong>"},
					)
					i = closePos + 2
					continue
				}
				i += 2
				continue
			}
			i = closePos + 2
		default:
			i++
		}
	}
	return reps
}

func findMatchingBoldClose(seg string, start int) (closePos int, hasCode bool) {
	for i := start; i < len(seg); {
		switch seg[i] {
		case '\\':
			i += 2
		case '`':
			if end := scanCodeSpanEnd(seg, i); end > i {
				hasCode = true
				i = end
			} else {
				i += countRun(seg, i, '`')
			}
		case '<':
			if end := scanAngleEnd(seg, i); end > i {
				i = end
			} else {
				i++
			}
		case '*':
			run := countRun(seg, i, '*')
			if run == 2 {
				beforeClose := prevRuneOrNewline(seg, i)
				if !isPreviewSpace(beforeClose) {
					return i, hasCode
				}
			}
			i += run
		default:
			i++
		}
	}
	return -1, false
}

func countRun(s string, i int, ch byte) int {
	j := i
	for j < len(s) && s[j] == ch {
		j++
	}
	return j - i
}

// scanCodeSpanEnd returns the byte index right after the closing backtick run
// matching the opening run at start, or -1 if unmatched.
func scanCodeSpanEnd(s string, start int) int {
	n := countRun(s, start, '`')
	for i := start + n; i < len(s); {
		if s[i] == '`' {
			m := countRun(s, i, '`')
			if m == n {
				return i + m
			}
			i += m
			continue
		}
		i++
	}
	return -1
}

// scanAngleEnd skips an inline HTML tag or autolink starting at '<'.
func scanAngleEnd(s string, start int) int {
	if start+1 >= len(s) {
		return -1
	}
	next := s[start+1]
	if next != '/' && next != '!' && !isASCIIAlpha(next) {
		return -1
	}
	for i := start + 1; i < len(s); i++ {
		if s[i] == '\n' {
			return -1
		}
		if s[i] == '>' {
			return i + 1
		}
	}
	return -1
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func prevRuneOrNewline(s string, i int) rune {
	if i <= 0 {
		return '\n'
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

func nextRuneOrNewline(s string, i int) rune {
	if i >= len(s) {
		return '\n'
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}

// canStarOpen and canStarClose mirror mygo/ui/markdown/parser's '*' flanking rules.
func canStarOpen(before, after rune) bool {
	if isPreviewSpace(after) {
		return false
	}
	if isPreviewCJK(before) || isPreviewCJK(after) {
		return true
	}
	return !isPreviewPunct(after) || isPreviewSpace(before) || isPreviewPunct(before)
}

func canStarClose(before, after rune) bool {
	if isPreviewSpace(before) {
		return false
	}
	if isPreviewCJK(before) || isPreviewCJK(after) {
		return true
	}
	return !isPreviewPunct(before) || isPreviewSpace(after) || isPreviewPunct(after)
}

func isPreviewSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || unicode.Is(unicode.Zs, r)
}

func isPreviewPunct(r rune) bool {
	if r < utf8.RuneSelf {
		return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", byte(r)) >= 0
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isPreviewCJK(r rune) bool {
	if r < 0x2E80 {
		return r >= 0x2018 && r <= 0x201F
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF)
}
